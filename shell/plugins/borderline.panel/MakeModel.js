// Pure, Qt-free model of the Make tab: which fields a draft has, how they are
// read and written, and the frames between the panel and `borderline-panel make
// --panel`. Node tests run it directly.

var PROTOCOL = "borderline.make.v1"
var MAX_ANSWER = 4 * 1024 * 1024
var MAX_REQUEST = 256 * 1024
var KINDS = ["skill", "mcp", "api", "view", "cli"]
var STEPS = ["list", "open", "save", "drop", "review", "approve", "cancel", "view", "operations", "import"]
var QUEUE_FIELDS = ["project", "agent", "state", "summary"]

var EMPTY = {
  skill: { triggers: [], steps: "", reads: [], evidence: [], never: [], result: "", examples: { valid: [], unclear: "", forbidden: "" } },
  mcp: { program: "", args: [], pass: [], url: "", tools: [] },
  api: { method: "GET", origin: "", path: "/", inputs: [], key: "", header: "", keep: [], max_bytes: 0, seconds: 0, example: "" },
  view: { title: "", layout: "list", source: "queue", fields: ["project", "summary"], rows: [
    { project: "forge", agent: "codex", state: "blocked", summary: "Which branch should I use?" },
    { project: "tide", agent: "claude", state: "working", summary: "Runs the tests" }
  ] },
  cli: { program: "", args: [], resume: false, model: "", budget: "", voice: "" }
}

function copy(value) {
  return JSON.parse(JSON.stringify(value))
}

function emptyDraft(kind) {
  if (KINDS.indexOf(kind) < 0) return null
  var draft = { kind: kind, name: "", about: "", project: "" }
  draft[kind] = copy(EMPTY[kind])
  return draft
}

// The service leaves out what is empty or sends null for it.
function filled(draft) {
  if (!draft || KINDS.indexOf(draft.kind) < 0) return null
  var out = emptyDraft(draft.kind)
  var part = draft[draft.kind] || {}
  out.name = draft.name || ""
  out.about = draft.about || ""
  out.project = draft.project || ""
  merge(out[draft.kind], part)
  return out
}

function merge(into, from) {
  for (var key in into) {
    if (from[key] === null || from[key] === undefined) continue
    if (key === "examples") merge(into[key], from[key])
    else into[key] = copy(from[key])
  }
}

// The fields of a draft in the order of the form. The id says where the value
// is, and its last part is the field that a finding of the service names.
//   line, text   a string on one or more lines
//   lines        a list, one entry on each line
//   choice       one of options
//   toggle       yes or no
//   picks        some of options
//   rows         a list of small forms
// The list only depends on the kind and the offer, so typing never rebuilds it.
function fields(kind, offer) {
  var line = function(id) { return { id: id, type: "line" } }
  var lines = function(id) { return { id: id, type: "lines" } }
  var text = function(id) { return { id: id, type: "text" } }
  var first = [line("name"), line("about")]
  switch (kind) {
    case "skill":
      return first.concat([
        lines("skill.triggers"), text("skill.steps"), lines("skill.reads"), lines("skill.evidence"), lines("skill.never"),
        text("skill.result"), lines("skill.examples.valid"), line("skill.examples.unclear"), line("skill.examples.forbidden")
      ])
    case "mcp":
      return first.concat([line("project"), line("mcp.program"), lines("mcp.args"), lines("mcp.pass"), line("mcp.url")])
        .concat(offer && offer.length > 0 ? [{ id: "mcp.tools", type: "picks", options: offer }] : [])
    case "api":
      return first.concat([
        line("project"), { id: "api.method", type: "choice", options: ["GET", "POST", "PUT", "PATCH", "DELETE"] },
        line("api.origin"), line("api.path"), { id: "api.inputs", type: "rows" }, line("api.key"), line("api.header"),
        lines("api.keep"), text("api.example")
      ])
    case "view":
      return first.concat([
        line("view.title"), { id: "view.layout", type: "choice", options: ["list", "table", "cards"] },
        { id: "view.source", type: "choice", options: ["queue", "rows"] },
        { id: "view.fields", type: "picks", options: QUEUE_FIELDS.map(function(name) { return { name: name, about: "", reads: true } }) },
        lines("view.fields"), { id: "view.rows", type: "rows" }
      ])
    case "cli":
      return first.concat([
        line("project"), line("cli.program"), lines("cli.args"), { id: "cli.resume", type: "toggle" },
        line("cli.model"), line("cli.budget"), line("cli.voice")
      ])
  }
  return []
}

// Some fields only make sense next to what others say.
function isShown(draft, field) {
  if (!draft) return false
  if (field.id === "mcp.url") return draft.mcp.program === ""
  if (field.id === "mcp.program" || field.id === "mcp.args" || field.id === "mcp.pass") return draft.mcp.url === ""
  if (field.id === "view.fields") return (draft.view.source === "queue") === (field.type === "picks")
  return true
}

// The small form of one row.
function columns(draft, id) {
  if (id === "api.inputs") {
    return [
      { id: "name", type: "line" }, { id: "in", type: "choice", options: ["query", "path", "body"] },
      { id: "type", type: "choice", options: ["string", "integer", "boolean"] }, { id: "required", type: "toggle" }, { id: "sample", type: "line" }
    ]
  }
  return draft.view.fields.map(function(name) { return { id: name, type: "line", label: name } })
}

function emptyRow(id) {
  return id === "api.inputs" ? { name: "", "in": "query", type: "string", required: false, sample: "" } : {}
}

function lastPart(id) {
  return id.slice(id.lastIndexOf(".") + 1)
}

function get(draft, id) {
  var at = draft
  var parts = id.split(".")
  for (var i = 0; i < parts.length; i++) {
    if (at === null || at === undefined) return undefined
    at = at[parts[i]]
  }
  return at
}

// Returns a new draft, so that QML notices the change.
function set(draft, id, value) {
  var out = copy(draft)
  var parts = id.split(".")
  var at = out
  for (var i = 0; i < parts.length - 1; i++) at = at[parts[i]]
  at[parts[parts.length - 1]] = value
  return out
}

function toLines(list) {
  return Array.isArray(list) ? list.join("\n") : ""
}

function fromLines(text) {
  return String(text).split("\n").map(function(line) { return line.trim() }).filter(function(line) { return line !== "" })
}

// Turns one entry of a "picks" field on or off. They stay in the order of the
// options.
function pick(chosen, options, name) {
  var on = chosen.indexOf(name) < 0
  return options.map(function(option) { return option.name }).filter(function(other) {
    return other === name ? on : chosen.indexOf(other) >= 0
  })
}

function nextOf(options, value) {
  return options[(options.indexOf(value) + 1) % options.length]
}

// "Wrap up" is typed more easily than wrap-up.
function cleanName(raw) {
  return String(raw).toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 31).replace(/-+$/, "")
}

// What a draft looks like when it is sent. A view's rows only keep its fields.
function toSend(draft) {
  var out = copy(draft)
  out.name = cleanName(out.name)
  out.about = out.about.trim()
  out.project = out.project.trim()
  if (out.kind === "view") {
    out.view.rows = out.view.rows.map(function(row) {
      var kept = {}
      out.view.fields.forEach(function(name) { kept[name] = String(row[name] || "") })
      return kept
    })
  }
  return out
}

// What the service said about a field. It no longer counts once the field holds
// something else than what was saved.
function findingsFor(tool, draft, id) {
  if (!tool || JSON.stringify(get(filled(tool.draft), id)) !== JSON.stringify(get(draft, id))) return []
  var name = lastPart(id)
  var findings = tool.findings
  return (findings || []).filter(function(finding) { return finding.field === name })
}

// Findings about a field that the form doesn't show, such as a limit.
function otherFindings(findings, shown) {
  var names = shown.map(function(field) { return lastPart(field.id) })
  return (findings || []).filter(function(finding) { return names.indexOf(finding.field) < 0 })
}

function isStopped(findings) {
  return (findings || []).some(function(finding) { return finding.stops === true })
}

// The state of an item in the list, as a string key.
function itemState(item) {
  if (item.changed) return "make.state.changed"
  if (item.now > 0) return item.draft ? "make.state.used_draft" : "make.state.used"
  return item.draft ? "make.state.draft" : "make.state.off"
}

// Builds one request. Returns null for a step that doesn't exist and for a yes
// without the digest of a preview.
function buildRequest(id, step, extra) {
  if (STEPS.indexOf(step) < 0) return null
  var frame = { protocol: PROTOCOL, id: id, "do": step }
  for (var key in extra || {}) frame[key] = extra[key]
  if (step === "approve" && (typeof frame.digest !== "string" || frame.digest.indexOf("sha256:") !== 0)) return null
  var line = JSON.stringify(frame)
  return line.length > MAX_REQUEST ? null : line + "\n"
}

// Reads one answer. Everything in it is shown as plain text.
function parseAnswer(line) {
  if (typeof line !== "string" || line.length === 0 || line.length > MAX_ANSWER) return null
  var frame
  try {
    frame = JSON.parse(line)
  } catch (e) {
    return null
  }
  if (!frame || typeof frame !== "object" || frame.protocol !== PROTOCOL || typeof frame.id !== "number") return null
  if (typeof frame.ok !== "boolean") return null
  if (!frame.ok && !frame.error) frame.error = ""
  return frame
}

// Marks the lines that a change adds or takes away. It only looks for what is
// the same at the beginning and the end, which is enough for a small file.
function diffLines(before, after) {
  var a = before === "" ? [] : before.split("\n")
  var b = after === "" ? [] : after.split("\n")
  var top = 0
  while (top < a.length && top < b.length && a[top] === b[top]) top++
  var end = 0
  while (end < a.length - top && end < b.length - top && a[a.length - 1 - end] === b[b.length - 1 - end]) end++
  var mark = function(sign) { return function(line) { return { sign: sign, text: line } } }
  return b.slice(0, top).map(mark(" "))
    .concat(a.slice(top, a.length - end).map(mark("-")))
    .concat(b.slice(top, b.length - end).map(mark("+")))
    .concat(b.slice(b.length - end).map(mark(" ")))
}

function diffText(before, after) {
  return diffLines(before, after).map(function(line) { return line.sign + " " + line.text }).join("\n")
}

function onlyChanged(before, after) {
  return diffText(before, after).split("\n").filter(function(line) { return line.charAt(0) !== " " }).join("\n")
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    PROTOCOL: PROTOCOL, KINDS: KINDS, STEPS: STEPS, EMPTY: EMPTY, MAX_REQUEST: MAX_REQUEST,
    emptyDraft: emptyDraft, filled: filled, fields: fields, isShown: isShown, columns: columns, emptyRow: emptyRow, lastPart: lastPart, get: get, set: set,
    toLines: toLines, fromLines: fromLines, pick: pick, nextOf: nextOf, cleanName: cleanName, toSend: toSend,
    findingsFor: findingsFor, otherFindings: otherFindings, isStopped: isStopped, itemState: itemState,
    buildRequest: buildRequest, parseAnswer: parseAnswer, diffText: diffText, onlyChanged: onlyChanged
  }
}
