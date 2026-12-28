import QtQuick
import Quickshell
import Quickshell.Io
import "ArrangeModel.js" as Arrange
import "Model.js" as Model

// The panel's end of the arrange socket. It is there only while the Arrange
// view is open. Nothing on the desktop changes by a message alone: the service
// answers with a draft, and apply() sends that one draft back, once.
Item {
  id: root
  visible: false

  // "loading" until the service first answers or fails to, then "ready" or
  // "unavailable".
  property string serviceState: "loading"
  property var scene: null
  property var draft: null
  // What was last asked for, until it is applied, refused or dropped. The
  // draft for it can still be on its way.
  property var wish: null
  // What came of the last request, as [key, args], and whether it went wrong.
  property var note: null
  property bool noteBad: false
  // How many answers are due.
  property int waiting: 0
  readonly property bool busy: waiting > 0
  property int space: 0
  property int retriesLeft: 3

  // Windows were moved, which can take the keyboard away from the panel.
  signal moved()

  readonly property bool ready: serviceState === "ready" && scene !== null
  readonly property string socketPath: {
    var rt = Quickshell.env("XDG_RUNTIME_DIR") || ""
    return rt !== "" ? (rt + "/borderline/borderline-arrange.sock") : ""
  }

  Component.onCompleted: connect()

  function connect() {
    if (socketPath === "") lost()
    else if (!socket.connected) {
      waiting = 1
      socket.connected = true
    }
  }

  // Shows a space, 0 for the one the person is on.
  function look(which) {
    retriesLeft = 3
    space = which
    if (socket.connected) socket.send("look", { space: which })
    else connect()
  }

  function propose(change) {
    if (!ready || !change) return
    note = null
    waiting++
    wish = change
    socket.send("propose", change)
  }

  // An answer that is still due belongs to a newer wish than this draft.
  function apply() {
    if (!ready || busy || draft === null) return
    waiting++
    socket.send("apply", { proposal: draft.proposal })
  }

  function drop() {
    if (wish !== null && ready) socket.send("drop", {})
    forget()
  }

  function forget() {
    draft = null
    wish = null
  }

  function save() {
    if (!ready || busy) return
    drop()
    note = null
    waiting++
    socket.send("save", { space: scene.space })
  }

  // The picture stays, but nothing can be asked for any more.
  function lost() {
    if (busy && serviceState === "ready") {
      note = ["arrange.result.lost", []]
      noteBad = true
    }
    waiting = 0
    forget()
    serviceState = "unavailable"
  }

  function take(kind, frame) {
    if (kind === "hello_ack") {
      socket.send("look", { space: space })
    } else if (kind === "scene") {
      if (serviceState !== "ready") waiting = 0
      scene = frame
      serviceState = "ready"
      retriesLeft = 3
    } else if (kind === "preview") {
      waiting = Math.max(0, waiting - 1)
      if (wish !== null) draft = frame
    } else if (frame.change === "look") {
      // Hyprland doesn't answer. The service tries again when asked.
      waiting = 0
      forget()
      serviceState = "unavailable"
    } else {
      // An outcome of a restore that is over doesn't end a newer draft.
      if (frame.outcome !== "late") {
        waiting = Math.max(0, waiting - 1)
        forget()
      }
      note = Arrange.resultLine(frame)
      noteBad = frame.outcome === "refused" || frame.outcome === "failed"
      if (Arrange.movedWindows(frame)) moved()
    }
  }

  Socket {
    id: socket
    path: root.socketPath
    connected: false

    function send(kind, fields) {
      write(Arrange.buildFrame(kind, fields))
      flush()
    }

    onConnectedChanged: {
      if (connected) send("hello", {})
      else root.lost()
    }
    // Never disconnect in here. Quickshell 0.3 drops the socket itself right
    // after this handler, and takes the whole shell down if it is already gone.
    onError: root.lost()

    parser: SplitParser {
      splitMarker: "\n"
      onRead: function(line) {
        if (!socket.connected) return
        var got = Arrange.parseFrame(String(line), Model.sanitizeText)
        if (got.ok && got.kind !== "error") {
          root.take(got.kind, got.frame)
          return
        }
        console.warn("borderline.panel: the arrange service said " + (got.ok ? got.frame.error : got.error))
        socket.connected = false
      }
    }
  }

  // Runs only while an answer is due, so a service that hangs is reported too.
  // Moving many windows takes a while, a picture does not.
  Timer {
    interval: root.serviceState === "ready" ? 20000 : 3000
    running: root.busy
    onTriggered: {
      root.lost()
      socket.connected = false
    }
  }

  // The service can start after the panel, or start again.
  Timer {
    interval: 5000
    running: root.serviceState === "unavailable" && !root.busy && root.retriesLeft > 0
    onTriggered: {
      root.retriesLeft--
      if (socket.connected) socket.send("look", { space: root.space })
      else root.connect()
    }
  }
}
