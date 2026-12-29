// Pure, Qt-free logic for the Arrange view: the messages to and from the
// arrange socket, and what a key or a drag means. Tested with Node.

var PROTOCOL = "borderline.arrange.v1"
var MAX_FRAME_BYTES = 64 * 1024
var MAX_WINDOWS = 40
var MAX_LIST = 64
// A key moves a floating window by this part of the screen.
var NUDGE = 0.05

var REQUESTS = {
  hello: [],
  look: ["space"],
  propose: ["change", "window", "other", "place", "layout", "space"],
  apply: ["proposal"],
  drop: [],
  save: ["space"]
}

// One line for the service, or null when it isn't a request it knows.
function buildFrame(kind, fields) {
  if (!Object.prototype.hasOwnProperty.call(REQUESTS, kind)) return null
  var frame = { protocol: PROTOCOL, kind: kind }
  for (var key in fields || {}) {
    if (REQUESTS[kind].indexOf(key) < 0) return null
    frame[key] = fields[key]
  }
  return JSON.stringify(frame) + "\n"
}

// What each answer holds. A type in brackets is a list of it.
var PLACE = { x: "number", y: "number", w: "number", h: "number" }
var SHAPES = {
  hello_ack: {},
  error: { error: "string" },
  scene: {
    space: "number", shown: "number", layout: "string", width: "number", height: "number", spaces: ["number"], undo: "boolean",
    windows: [{
      id: "string", name: "string", title: "string", place: PLACE,
      floating: "boolean", pinned: "boolean", fullscreen: "boolean", grouped: "boolean"
    }],
    saved: [{ id: "string", name: "string", space: "number", windows: "number", saved_at: "number", before: "boolean" }]
  },
  preview: {
    proposal: "string", seconds: "number", change: "string", window: "string", other: "string", space: "number", layout: "string",
    after: [{ id: "string", place: PLACE, floating: "boolean", pinned: "boolean" }],
    leaving: ["string"], missing: ["string"], several: ["string"], brings: [{ name: "string", space: "number" }],
    stays: ["string"], twins: ["string"], by_hand: ["string"], closed: "number", screen_gone: "boolean", wait_for: "number"
  },
  result: { outcome: "string", reason: "string", change: "string", window: "string", space: "number", missing: ["string"] }
}

// Returns value with only what shape names, or throws. Text goes through clean.
function shaped(value, shape, clean) {
  if (typeof shape === "string") {
    if (typeof value !== shape || (shape === "number" && !isFinite(value))) throw new Error("wrong type")
    return shape === "string" ? clean(value) : value
  }
  if (Array.isArray(shape)) {
    if (!Array.isArray(value) || value.length > MAX_LIST) throw new Error("wrong list")
    return value.map(function(one) { return shaped(one, shape[0], clean) })
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("wrong type")
  for (var key in value) {
    if (!Object.prototype.hasOwnProperty.call(shape, key)) throw new Error("unknown field")
  }
  var out = {}
  for (var name in shape) out[name] = shaped(value[name], shape[name], clean)
  return out
}

// Strictly reads one line of the service. clean is Model.sanitizeText.
function parseFrame(line, clean) {
  if (typeof line !== "string" || line.length > MAX_FRAME_BYTES) return { ok: false, error: "frame too large" }
  var raw
  try {
    raw = JSON.parse(line)
  } catch (e) {
    return { ok: false, error: "invalid json" }
  }
  if (!raw || typeof raw !== "object" || raw.protocol !== PROTOCOL) return { ok: false, error: "protocol mismatch" }
  if (typeof raw.kind !== "string" || !Object.prototype.hasOwnProperty.call(SHAPES, raw.kind)) return { ok: false, error: "unknown kind" }
  var kind = raw.kind
  delete raw.protocol
  delete raw.kind
  try {
    var frame = shaped(raw, SHAPES[kind], function(text) { return clean(text, 120) })
    if (kind === "scene") {
      frame.windows = frame.windows.slice(0, MAX_WINDOWS)
      if (frame.width < 1 || frame.height < 1) return { ok: false, error: "no screen" }
    }
    return { ok: true, kind: kind, frame: frame }
  } catch (e) {
    return { ok: false, error: e.message }
  }
}

function find(list, id) {
  for (var i = 0; i < (list || []).length; i++) {
    if (list[i].id === id) return list[i]
  }
  return null
}

// The windows as they would be after the draft.
function withDraft(windows, draft) {
  if (!draft) return windows
  return windows.map(function(w) {
    var after = find(draft.after, w.id)
    if (!after && draft.leaving.indexOf(w.id) < 0) return w
    var out = {}
    for (var key in w) out[key] = w[key]
    out.leaving = !after
    if (after) {
      out.place = after.place
      out.floating = after.floating
      out.pinned = after.pinned
    }
    return out
  })
}

// The window that Tab comes to: from the left to the right, top to bottom.
function step(windows, id, by) {
  var sorted = windows.slice().sort(function(a, b) {
    return a.place.x - b.place.x || a.place.y - b.place.y || (a.id < b.id ? -1 : 1)
  })
  if (sorted.length === 0) return ""
  for (var i = 0; i < sorted.length; i++) {
    if (sorted[i].id === id) return sorted[(i + by + sorted.length) % sorted.length].id
  }
  return sorted[by > 0 ? 0 : sorted.length - 1].id
}

function middle(p) { return { x: p.x + p.w / 2, y: p.y + p.h / 2 } }

function isTile(w) { return !!w && !w.floating && !w.fullscreen && !w.grouped }

// The tile that lies beside w, dx or dy being the direction. Null at the edge.
function neighbour(windows, w, dx, dy) {
  var from = middle(w.place), best = null, bestFar = Infinity
  windows.forEach(function(o) {
    if (o.id === w.id || !isTile(o)) return
    var at = middle(o.place)
    var along = (at.x - from.x) * dx + (at.y - from.y) * dy
    var beside = Math.abs(at.x - from.x) * Math.abs(dy) + Math.abs(at.y - from.y) * Math.abs(dx)
    if (along < 0.01) return
    // One that only lies across a corner is no neighbour, if there is another.
    var far = along + beside * 2
    if (far < bestFar) {
      best = o
      bestFar = far
    }
  })
  return best
}

function clampPlace(p) {
  var w = Math.min(1, Math.max(0.05, p.w)), h = Math.min(1, Math.max(0.05, p.h))
  var round = function(v) { return Math.round(v * 10000) / 10000 }
  return {
    x: round(Math.min(1 - w, Math.max(0, p.x))), y: round(Math.min(1 - h, Math.max(0, p.y))),
    w: round(w), h: round(h)
  }
}

// What an arrow key asks for: a floating window moves a little, on from where
// the last wish put it, and a tile trades places with the one beside it.
function moveByKey(scene, wish, id, dx, dy) {
  var w = find(scene.windows, id)
  if (!w) return null
  if (w.floating) {
    var p = wish && wish.change === "place" && wish.window === id ? wish.place : w.place
    return { change: "place", window: id, place: clampPlace({ x: p.x + dx * NUDGE, y: p.y + dy * NUDGE, w: p.w, h: p.h }) }
  }
  var other = isTile(w) ? neighbour(scene.windows, w, dx, dy) : null
  return other ? { change: "swap", window: id, other: other.id } : null
}

// What it means to let go of a window with its corner at x, y and the pointer
// at px, py, all as parts of the screen.
function moveByDrag(scene, id, x, y, px, py) {
  var w = find(scene.windows, id)
  if (!w) return null
  if (w.floating) return { change: "place", window: id, place: clampPlace({ x: x, y: y, w: w.place.w, h: w.place.h }) }
  if (!isTile(w)) return null
  for (var i = 0; i < scene.windows.length; i++) {
    var o = scene.windows[i], p = o.place
    if (o.id !== id && isTile(o) && px >= p.x && px < p.x + p.w && py >= p.y && py < p.y + p.h) {
      return { change: "swap", window: id, other: o.id }
    }
  }
  return null
}

// The spaces that a window can go to: those there are, and an empty one.
function targets(scene) {
  var all = scene.spaces.filter(function(s) { return s >= 1 && s <= 10 })
  for (var next = 1; next <= 10; next++) {
    if (all.indexOf(next) < 0) {
      all.push(next)
      break
    }
  }
  return all.sort(function(a, b) { return a - b })
}

// The layout that the key for restoring asks for: one after the other.
function nextLayout(scene, wish) {
  if (scene.saved.length === 0) return ""
  for (var i = 0; i < scene.saved.length; i++) {
    if (wish && wish.layout === scene.saved[i].id) return scene.saved[(i + 1) % scene.saved.length].id
  }
  return scene.saved[0].id
}

// Puts args into %1, %2 at once, so that a name with a "%2" in it stays whole.
function fill(text, args) {
  return String(text).replace(/%([1-9])/g, function(all, n) {
    return n <= args.length ? String(args[n - 1]) : all
  })
}

// What the draft says, as [key, args] for each line. The first is the change.
function draftLines(d) {
  var lines = [["arrange.draft." + d.change, d.change === "swap" ? [d.window, d.other]
    : d.change === "space" ? [d.window, d.space]
    : d.change === "restore" || d.change === "undo" ? [d.space] : [d.window]]]
  var list = function(key, names, more) {
    if (names.length > 0) lines.push(["arrange.detail." + key, [names.join(", ")].concat(more || [])])
  }
  if (d.layout) lines.push(["arrange.detail.layout_" + d.layout, []])
  if (d.screen_gone) lines.push(["arrange.detail.screen_gone", []])
  d.brings.forEach(function(b) { lines.push(["arrange.detail.brings", [b.name, b.space]]) })
  list("missing", d.missing)
  if (d.wait_for > 0) lines.push(["arrange.detail.wait_for", [d.wait_for]])
  list("several", d.several)
  list("twins", d.twins)
  list("stays", d.stays)
  list("by_hand", d.by_hand)
  if (d.closed > 0) lines.push(["arrange.detail.closed", [d.closed]])
  // Putting tiles back gives them the keyboard in turn, away from the panel.
  if (d.change === "restore" || d.change === "undo") lines.push(["arrange.detail.keyboard", []])
  return lines
}

var REASONS = ["locked", "no_panel", "no_desktop", "closed", "replaced", "changed", "expired", "used", "unknown", "fullscreen",
  "grouped", "pinned", "not_tiled", "scrolling", "already", "empty", "none_open", "no_layout", "no_undo", "disk", "layout"]

// What came of it, as [key, args].
function resultLine(r) {
  if (r.outcome === "done") {
    if (r.change === "save") return ["arrange.result.saved", [r.space]]
    if (r.missing.length > 0) return ["arrange.result.done_missing", [r.missing.join(", ")]]
    return ["arrange.result.done", []]
  }
  if (r.outcome === "late") return ["arrange.result.late", [r.window]]
  if (r.outcome === "refused" && REASONS.indexOf(r.reason) >= 0) return ["arrange.reason." + r.reason, []]
  return ["arrange.result.failed", []]
}

// Whether windows were moved because this panel asked for it a moment ago. For a
// window that opens late the service leaves the keyboard alone.
function movedWindows(r) {
  return r.change !== "save" && (r.outcome === "done" || r.outcome === "failed")
}

// The layouts this panel saved itself have a name in the person's language.
function layoutLine(saved) {
  var own = /^space-(\d+)(-before)?$/.exec(saved.id)
  if (!own) return ["arrange.layout.other", [saved.name]]
  return [own[2] ? "arrange.layout.before" : "arrange.layout.space", [own[1]]]
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    PROTOCOL: PROTOCOL, MAX_WINDOWS: MAX_WINDOWS, REASONS: REASONS,
    buildFrame: buildFrame, parseFrame: parseFrame, find: find, withDraft: withDraft, step: step, neighbour: neighbour,
    moveByKey: moveByKey, moveByDrag: moveByDrag, targets: targets, nextLayout: nextLayout, fill: fill,
    draftLines: draftLines, resultLine: resultLine, movedWindows: movedWindows, layoutLine: layoutLine
  }
}
