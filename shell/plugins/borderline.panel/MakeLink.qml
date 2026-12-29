import QtQuick
import Quickshell
import Quickshell.Io
import "MakeModel.js" as Make

// Talks to `borderline-panel make --panel` for the Make tab, and keeps what the
// person typed while the panel is closed. The program is a child of the shell
// and only runs while the tab is on show. The service's socket is not used for
// this. The pipe is no wall against a program that already runs as the person:
// it could write into it through /proc, as it could write the files itself.
Item {
  id: root
  visible: false

  // The tab is on show.
  property bool wanted: false
  property string program: {
    var home = Quickshell.env("HOME") || ""
    return home !== "" ? home + "/.local/bin/borderline-panel" : ""
  }

  // "loading", "ready" or "offline".
  property string phase: "loading"
  // "list", "form" or "review".
  property string page: "list"
  property var items: []
  property string error: ""
  // A string key, or "".
  property string notice: ""

  // The form.
  property var draft: null
  property var tool: null
  property var conflict: null
  property var operations: []
  // Counts up when the form gets new values, so the fields read them again.
  property int epoch: 0
  // "Back" was pressed once with something that isn't saved.
  property bool leaving: false
  readonly property bool unsaved: draft !== null && tool !== null
    && JSON.stringify(Make.filled(tool.draft)) !== JSON.stringify(draft)
  readonly property var offer: tool && tool.offer ? tool.offer : []

  property var review: null

  property int lastId: 0
  property var waiting: null
  readonly property bool busy: waiting !== null
  property bool startAgain: false

  onWantedChanged: {
    if (wanted) root.start()
    // The program finishes what it does and ends once its input does.
    else maker.stdinEnabled = false
  }

  function start() {
    if (!root.wanted || root.program === "") return
    if (maker.running) {
      root.startAgain = true
      return
    }
    root.startAgain = false
    root.phase = "loading"
    maker.stdinEnabled = true
    maker.running = true
  }

  function ended() {
    root.waiting = null
    root.notice = ""
    if (root.page === "review") {
      root.review = null
      root.page = root.draft ? "form" : "list"
    }
    if (root.startAgain) root.start()
    else if (root.wanted) root.phase = "offline"
  }

  function ask(step, extra, then) {
    if (root.busy || !maker.running) return
    var id = root.lastId + 1
    var line = Make.buildRequest(id, step, extra)
    root.error = ""
    root.notice = line === null ? "make.too_long" : ""
    if (line === null) return
    root.lastId = id
    root.waiting = { id: id, then: then }
    maker.write(line)
  }

  function take(line) {
    var answer = Make.parseAnswer(line)
    if (answer === null || !root.waiting || answer.id !== root.waiting.id) {
      console.warn("borderline.panel: Make's program gave an answer that can't be read")
      maker.stdinEnabled = false
      return
    }
    var then = root.waiting.then
    root.waiting = null
    if (!answer.ok) root.error = answer.error
    then(answer)
  }

  function refresh() {
    ask("list", {}, function(answer) {
      if (answer.ok) root.items = answer.list || []
      root.phase = "ready"
    })
  }

  function fill(tool) {
    root.tool = tool
    root.draft = Make.filled(tool.draft)
    root.conflict = null
    root.operations = []
    root.leaving = false
    root.page = "form"
    root.epoch++
  }

  function newDraft(kind) {
    root.error = ""
    root.notice = ""
    root.fill({ key: "", rev: 0, draft: Make.emptyDraft(kind), findings: [], now: 0, versions: [], brief: "", offer: [] })
  }

  function openTool(key) {
    ask("open", { key: key }, function(answer) {
      if (answer.ok) root.fill(answer.item)
    })
  }

  function edit(id, value) {
    if (!root.draft) return
    root.leaving = false
    root.draft = Make.set(root.draft, id, value)
  }

  // Saves the form. then runs only if that worked.
  function save(then) {
    if (!root.draft) return
    var sent = Make.toSend(root.draft)
    // Under another name it is another draft.
    var same = root.tool.key === sent.kind + "/" + sent.name
    var before = root.draft
    ask("save", { draft: sent, rev: same ? root.tool.rev : 0 }, function(answer) {
      if (answer.ok && root.draft !== before) {
        // More was typed in the meantime. It stays, and is not saved yet.
        root.tool = answer.item
      } else if (answer.ok) {
        root.fill(answer.item)
        if (then) then()
        else root.notice = "make.saved"
      } else if (answer.conflict) {
        root.conflict = answer.conflict
      }
    })
  }

  function takeTheirs() {
    var tool = Object.assign({}, root.tool)
    tool.draft = root.conflict.draft
    tool.rev = root.conflict.rev
    tool.key = root.conflict.draft.kind + "/" + root.conflict.draft.name
    root.error = ""
    root.fill(tool)
  }

  function keepMine() {
    var tool = Object.assign({}, root.tool)
    tool.rev = root.conflict.rev
    tool.key = root.conflict.draft.kind + "/" + root.conflict.draft.name
    root.tool = tool
    root.conflict = null
    root.save(null)
  }

  function openReview(action, key, to) {
    ask("review", { action: action, key: key, to: to || 0 }, function(answer) {
      if (!answer.ok) return
      root.review = answer.review
      root.page = "review"
    })
  }

  // Only the button of the review calls this.
  function approve() {
    var seen = root.review
    if (!seen || !seen.ready) return
    var dirty = root.unsaved
    ask("approve", { digest: seen.digest }, function(answer) {
      root.review = null
      if (answer.ok) root.items = answer.list || []
      root.page = root.draft ? "form" : "list"
      var error = root.error
      if (!root.draft) {
        if (answer.ok) root.notice = "make.done." + seen.action
        return
      }
      // The form shows what is now, such as the tools that a look has found.
      var before = root.draft
      ask("open", { key: seen.key }, function(opened) {
        if (opened.ok && !dirty && root.draft === before) root.fill(opened.item)
        else if (opened.ok) root.tool = opened.item
        root.error = error
        root.notice = answer.ok ? "make.done." + seen.action : ""
      })
    })
  }

  function cancelReview() {
    root.review = null
    root.page = root.draft ? "form" : "list"
    ask("cancel", {}, function() {})
  }

  function dropDraft() {
    ask("drop", { key: root.tool.key }, function(answer) {
      if (!answer.ok) return
      root.items = answer.list || []
      root.showList()
    })
  }

  function leave() {
    if (root.unsaved && !root.leaving) root.leaving = true
    else root.showList()
  }

  function showList() {
    root.leaving = false
    root.draft = null
    root.tool = null
    root.conflict = null
    root.page = "list"
    root.refresh()
  }

  function openView(name) {
    ask("view", { key: name }, function() {})
  }

  function readOperations(file) {
    root.operations = []
    ask("operations", { file: file }, function(answer) {
      if (answer.ok) root.operations = (answer.operations || []).map(function(op) { return { id: op.id, about: op.about, file: file } })
    })
  }

  function importOperation(op) {
    ask("import", { file: op.file, operation: op.id }, function(answer) {
      if (!answer.ok) return
      var next = Make.filled(answer.draft)
      next.name = root.draft.name
      next.project = root.draft.project
      root.draft = next
      root.operations = []
      root.epoch++
    })
  }

  function copy(text) {
    Quickshell.clipboardText = text
  }

  Process {
    id: maker
    command: [root.program, "make", "--panel"]
    stdinEnabled: true
    running: false
    onRunningChanged: {
      if (running) root.refresh()
      else root.ended()
    }
    stdout: SplitParser {
      splitMarker: "\n"
      onRead: function(line) { root.take(String(line)) }
    }
  }
}
