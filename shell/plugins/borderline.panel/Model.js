// Pure, Qt-free view-model and UI-safety helpers for the borderline.panel
// Quickshell plugin. Kept locale- and Qt-free so Node tests can verify markup
// neutralization, length caps, and non-approval invariants directly.

var MAX_ITEMS = 64
var MAX_TITLE_LEN = 48
var MAX_SUMMARY_LEN = 120
var MAX_TOOLTIP_LEN = 140
var IPC_PROTOCOL = "borderline.ipc.v1"
var IPC_MAX_FRAME_BYTES = 64 * 1024
var IPC_MAX_SNAPSHOT_ITEMS = 64
var VERBS = ["do", "make", "arrange"]
var VALID_STATES = {
  idle: true,
  working: true,
  blocked: true,
  done: true,
  unknown: true
}

// Neutralize markup characters and control bytes before passing dynamic text
// to any shared tooltip, notification, or plain-text sink. All of these show
// plain text, so this is only a second guard, and "&" stays as it is. Doing it
// twice is harmless.
function sanitizeText(raw, maxLen) {
  var limit = (typeof maxLen === "number" && maxLen > 0) ? maxLen : MAX_SUMMARY_LEN
  var str = (raw === null || raw === undefined) ? "" : String(raw)
  // Replace control chars and newlines with single spaces.
  str = str.replace(/[\u0000-\u001F\u007F-\u009F]+/g, " ")
  // Invisible characters, and those that change the direction of the rest.
  str = str.replace(/[\u061C\u200B\u200E\u200F\u202A-\u202E\u2060-\u2069\uFEFF]/g, "")
  str = str.replace(/</g, "\u2039").replace(/>/g, "\u203A")
  str = str.replace(/\s+/g, " ").trim()
  if (str.length > limit) {
    // Not in the middle of an emoji.
    str = str.slice(0, Math.max(1, limit - 1)).replace(/[\uD800-\uDBFF]$/, "").trim() + "\u2026"
  }
  return str
}

function normalizeState(raw) {
  var key = (typeof raw === "string") ? raw.toLowerCase().trim() : ""
  return VALID_STATES[key] ? key : "unknown"
}

function normalizeVerb(raw) {
  var key = (typeof raw === "string") ? raw.toLowerCase().trim() : ""
  for (var i = 0; i < VERBS.length; i++) {
    if (VERBS[i] === key) return key
  }
  return "do"
}

// Make and Arrange are switched off: the panel is a list of notifications. Their
// code stays, and the bar's setting moreTabs brings them back:
// omarchy bar set borderline.panel moreTabs true --json
function shownVerbs(moreTabs) {
  return moreTabs === true ? VERBS : ["do"]
}

function shownVerb(raw, moreTabs) {
  var verb = normalizeVerb(raw)
  return shownVerbs(moreTabs).indexOf(verb) !== -1 ? verb : "do"
}

// Bound the fields of one item; preserve the strict distinction between a
// plain blocked state and a trusted structured approval.
function sanitizeItem(entry, index) {
  var projectVal = (entry.project !== undefined) ? entry.project : entry.project_id
  var agentVal = (entry.agent !== undefined) ? entry.agent : entry.agent_name
  return {
    id: sanitizeText(entry.id || ("item-" + (index + 1)), MAX_SUMMARY_LEN),
    project: sanitizeText(projectVal || "unknown project", MAX_TITLE_LEN),
    agent: sanitizeText(agentVal || "unknown agent", MAX_TITLE_LEN),
    observedState: normalizeState(entry.observedState || entry.state),
    summary: sanitizeText(entry.summary || "", MAX_SUMMARY_LEN),
    source: sanitizeText(entry.source || "unknown source", MAX_TITLE_LEN),
    isApproval: entry.trustedStructuredApproval === true || entry.trusted_structured_approval === true,
    stale: entry.stale === true
  }
}

// Bound the collection size too.
function sanitizeItems(rawList, maxItems) {
  if (!Array.isArray(rawList)) return []
  var cap = (typeof maxItems === "number" && maxItems > 0) ? Math.min(maxItems, MAX_ITEMS) : MAX_ITEMS
  var out = []
  for (var i = 0; i < rawList.length && out.length < cap; i++) {
    if (rawList[i] && typeof rawList[i] === "object") out.push(sanitizeItem(rawList[i], i))
  }
  return out
}

function stateLabelKey(item) {
  if (!item) return "state.unknown"
  if (item.isApproval === true) return "state.trusted_approval"
  switch (normalizeState(item.observedState)) {
    case "blocked": return "state.blocked_non_approval"
    case "working": return "state.working"
    case "idle": return "state.idle"
    case "done": return "state.done"
    default: return "state.unknown"
  }
}

function clampCount(n) {
  var num = Number(n)
  if (!isFinite(num) || num < 0) return 0
  return Math.min(99, Math.floor(num))
}

function isActionable(item) {
  if (!item || typeof item !== "object") return false
  return item.isApproval === true || normalizeState(item.observedState || item.state) === "blocked"
}

function countActionable(items) {
  return Array.isArray(items) ? clampCount(items.filter(isActionable).length) : 0
}

// Tooltip detail: who the first item is that needs the person, and why. Empty
// when nothing needs them.
function firstActionableText(items) {
  var first = Array.isArray(items) ? items.find(isActionable) : undefined
  if (!first) return ""
  return first.project + " / " + first.agent + (first.summary ? ": " + first.summary : "")
}

// The app that an agent runs in. The service puts the name of the app's socket
// in front of an id, such as "app-session/pane".
function sourceOf(id) {
  var app = /^([A-Za-z0-9]+)-[^\/]*\/[^\/]*$/.exec(String(id))
  if (!app) return "ipc.snapshot"
  return app[1] === "borderline" ? "Border-line" : app[1]
}

// The panel's banner above the cards, as a string key; "" for no banner.
function bannerKey(serviceState, queueStale, itemCount) {
  if (serviceState === "unavailable") return itemCount > 0 ? "panel.offline_outdated" : "panel.offline"
  return queueStale ? "panel.stale_banner" : ""
}

// What the panel says when it has no cards, as a string key; "" when the banner
// already says why. Only a fresh answer from the service counts as "none".
function emptyKey(serviceState, queueStale) {
  if (serviceState === "loading") return "empty.loading"
  return serviceState === "ready" && !queueStale ? "empty.queue" : ""
}

function canFocusItem(item, queueStale, focusEnabled) {
  if (!focusEnabled || queueStale || !item) return false
  if (item.stale === true) return false
  return item.id !== ""
}

// What the command behind "Go to it" and "Back" printed. Without a readable
// answer it didn't go anywhere, and whether there is a way back is as before.
function parseClick(text) {
  var result = null
  try {
    result = JSON.parse(String(text))
  } catch (e) {}
  if (!result || typeof result !== "object") result = {}
  return { went: result.went === true, why: String(result.why || ""), back: typeof result.back === "boolean" ? result.back : null }
}

// Why a click led nowhere, as a string key.
function noticeKey(verb, why) {
  if (verb === "back" && why === "gone") return "notice.back_gone"
  return ["gone", "busy", "nowhere"].indexOf(why) !== -1 ? "notice." + why : "notice.failed"
}

function utf8ByteLength(str) {
  var bytes = 0
  for (var i = 0; i < str.length; i++) {
    var code = str.charCodeAt(i)
    if (code < 0x80) {
      bytes += 1
    } else if (code < 0x800) {
      bytes += 2
    } else if (code >= 0xD800 && code <= 0xDBFF) {
      bytes += 4
      i++
    } else {
      bytes += 3
    }
  }
  return bytes
}

function hasOnlyAllowedKeys(obj, allowed) {
  var keys = Object.keys(obj)
  for (var i = 0; i < keys.length; i++) {
    if (!allowed[keys[i]]) return false
  }
  return true
}

var HELLO_ACK_KEYS = { protocol: true, kind: true, read_only: true }
var ERROR_FRAME_KEYS = { protocol: true, kind: true, error: true }
var SNAPSHOT_FRAME_KEYS = { protocol: true, kind: true, epoch: true, stale: true, items: true }
var SNAPSHOT_ITEM_KEYS = {
  id: true,
  project_id: true,
  agent_name: true,
  state: true,
  summary: true,
  trusted_structured_approval: true
}

// Build a read-only newline-delimited borderline.ipc.v1 client request frame.
// Returns null for any disallowed or action/consent kind.
function buildClientFrame(kind) {
  if (kind !== "hello" && kind !== "get_snapshot" && kind !== "watch") return null
  return JSON.stringify({ protocol: IPC_PROTOCOL, kind: kind }) + "\n"
}

// Strictly parse one bounded newline-delimited borderline.ipc.v1 server frame.
// Rejects oversized frames, unknown fields, protocol mismatches, and any
// forged action/consent kinds.
function parseIpcFrame(rawLine) {
  if (typeof rawLine !== "string") {
    return { ok: false, error: "frame must be a string" }
  }
  var trimmed = rawLine.replace(/[\r\n]+$/, "")
  if (trimmed.length === 0) {
    return { ok: false, error: "empty frame" }
  }
  if (utf8ByteLength(trimmed) > IPC_MAX_FRAME_BYTES) {
    return { ok: false, error: "frame exceeds 64 KiB limit" }
  }

  var parsed
  try {
    parsed = JSON.parse(trimmed)
  } catch (e) {
    return { ok: false, error: "invalid json" }
  }

  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { ok: false, error: "frame must be a json object" }
  }
  if (parsed.protocol !== IPC_PROTOCOL) {
    return { ok: false, error: "protocol mismatch" }
  }

  if (parsed.kind === "hello_ack") {
    if (!hasOnlyAllowedKeys(parsed, HELLO_ACK_KEYS)) {
      return { ok: false, error: "unknown field in hello_ack" }
    }
    if (parsed.read_only !== true) {
      return { ok: false, error: "hello_ack must assert read_only=true" }
    }
    return {
      ok: true,
      protocol: IPC_PROTOCOL,
      kind: "hello_ack",
      readOnly: true
    }
  }

  if (parsed.kind === "error") {
    if (!hasOnlyAllowedKeys(parsed, ERROR_FRAME_KEYS)) {
      return { ok: false, error: "unknown field in error frame" }
    }
    if (typeof parsed.error !== "string") {
      return { ok: false, error: "error frame missing message" }
    }
    return {
      ok: true,
      protocol: IPC_PROTOCOL,
      kind: "error",
      error: sanitizeText(parsed.error, MAX_SUMMARY_LEN)
    }
  }

  if (parsed.kind === "queue_snapshot") {
    if (!hasOnlyAllowedKeys(parsed, SNAPSHOT_FRAME_KEYS)) {
      return { ok: false, error: "unknown field in queue_snapshot" }
    }
    if (typeof parsed.epoch !== "number" || !isFinite(parsed.epoch) || parsed.epoch < 0 || Math.floor(parsed.epoch) !== parsed.epoch) {
      return { ok: false, error: "invalid epoch" }
    }
    if (typeof parsed.stale !== "boolean") {
      return { ok: false, error: "invalid stale flag" }
    }
    if (!Array.isArray(parsed.items)) {
      return { ok: false, error: "items must be an array" }
    }
    if (parsed.items.length > IPC_MAX_SNAPSHOT_ITEMS) {
      return { ok: false, error: "items exceed snapshot limit" }
    }

    var mapped = []
    for (var i = 0; i < parsed.items.length; i++) {
      var item = parsed.items[i]
      if (!item || typeof item !== "object" || Array.isArray(item)) {
        return { ok: false, error: "snapshot item must be an object" }
      }
      if (!hasOnlyAllowedKeys(item, SNAPSHOT_ITEM_KEYS)) {
        return { ok: false, error: "unknown field in snapshot item" }
      }
      mapped.push({
        id: item.id,
        project_id: item.project_id,
        agent_name: item.agent_name,
        state: item.state,
        summary: item.summary,
        trusted_structured_approval: item.trusted_structured_approval === true,
        source: sourceOf(item.id),
        stale: parsed.stale === true
      })
    }

    // Long IDs are cut, so two cards can have the same one. The panel needs one
    // name for each card, and no ID has a line break. Those that need the person
    // come first.
    var seen = Object.create(null)
    var all = mapped.map(sanitizeItem)
    all.forEach(function(entry) {
      var n = seen[entry.id] = (seen[entry.id] || 0) + 1
      entry.key = n === 1 ? entry.id : entry.id + "\n" + n
    })
    var others = all.filter(function(entry) { return !isActionable(entry) })
    return {
      ok: true,
      protocol: IPC_PROTOCOL,
      kind: "queue_snapshot",
      epoch: parsed.epoch,
      stale: parsed.stale,
      items: all.filter(isActionable).concat(others),
      actionable: countActionable(all)
    }
  }

  return { ok: false, error: "disallowed or unknown frame kind" }
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    MAX_ITEMS: MAX_ITEMS,
    MAX_TITLE_LEN: MAX_TITLE_LEN,
    MAX_SUMMARY_LEN: MAX_SUMMARY_LEN,
    MAX_TOOLTIP_LEN: MAX_TOOLTIP_LEN,
    IPC_PROTOCOL: IPC_PROTOCOL,
    IPC_MAX_FRAME_BYTES: IPC_MAX_FRAME_BYTES,
    IPC_MAX_SNAPSHOT_ITEMS: IPC_MAX_SNAPSHOT_ITEMS,
    VERBS: VERBS,
    sanitizeText: sanitizeText,
    normalizeState: normalizeState,
    normalizeVerb: normalizeVerb,
    shownVerbs: shownVerbs,
    shownVerb: shownVerb,
    sanitizeItems: sanitizeItems,
    stateLabelKey: stateLabelKey,
    clampCount: clampCount,
    countActionable: countActionable,
    firstActionableText: firstActionableText,
    sourceOf: sourceOf,
    bannerKey: bannerKey,
    emptyKey: emptyKey,
    canFocusItem: canFocusItem,
    parseClick: parseClick,
    noticeKey: noticeKey,
    buildClientFrame: buildClientFrame,
    parseIpcFrame: parseIpcFrame
  }
}
