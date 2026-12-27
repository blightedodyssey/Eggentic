// Pure, Qt-free view-model and UI-safety helpers for the eggentic.aether
// Quickshell plugin. Kept locale- and Qt-free so Node tests can verify markup
// neutralization, length caps, and non-approval invariants directly.

var MAX_ITEMS = 12
var MAX_TITLE_LEN = 48
var MAX_SUMMARY_LEN = 120
var MAX_TOOLTIP_LEN = 140
var VERBS = ["do", "make", "arrange"]
var VALID_STATES = {
  idle: true,
  working: true,
  blocked: true,
  done: true,
  unknown: true
}

// Neutralize markup characters and control bytes before passing dynamic text
// to any shared tooltip, notification, or plain-text sink.
function sanitizeText(raw, maxLen) {
  var limit = (typeof maxLen === "number" && maxLen > 0) ? maxLen : MAX_SUMMARY_LEN
  var str = (raw === null || raw === undefined) ? "" : String(raw)
  // Replace control chars and newlines with single spaces.
  str = str.replace(/[\u0000-\u001F\u007F]+/g, " ")
  // Neutralize markup delimiters so AutoText sinks cannot parse HTML/rich tags.
  str = str.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
  str = str.replace(/\s+/g, " ").trim()
  if (str.length > limit) {
    str = str.slice(0, Math.max(1, limit - 1)).trim() + "\u2026"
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

// Bound collection size and fields; preserve the strict distinction between
// a plain blocked state and a trusted structured approval.
function sanitizeItems(rawList, maxItems) {
  if (!Array.isArray(rawList)) return []
  var cap = (typeof maxItems === "number" && maxItems > 0) ? Math.min(maxItems, MAX_ITEMS) : MAX_ITEMS
  var out = []
  for (var i = 0; i < rawList.length && out.length < cap; i++) {
    var entry = rawList[i]
    if (!entry || typeof entry !== "object") continue
    var itemState = normalizeState(entry.observedState || entry.state)
    var isTrustedApproval = entry.trustedStructuredApproval === true
    out.push({
      id: sanitizeText(entry.id || ("fixture-" + (i + 1)), MAX_TITLE_LEN),
      project: sanitizeText(entry.project || "sample-project", MAX_TITLE_LEN),
      agent: sanitizeText(entry.agent || "agent", MAX_TITLE_LEN),
      observedState: itemState,
      summary: sanitizeText(entry.summary || "", MAX_SUMMARY_LEN),
      source: sanitizeText(entry.source || "fixture", MAX_TITLE_LEN),
      isApproval: isTrustedApproval,
      stale: entry.stale === true
    })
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

function fixtureItems() {
  return sanitizeItems([
    {
      id: "proj-alpha/sess-alpha/pane-a1@g1",
      project: "proj-alpha",
      agent: "claude",
      observedState: "blocked",
      summary: "Sample fixture: waiting on clarification (not approval)",
      source: "fixture.snapshot",
      trustedStructuredApproval: false,
      stale: false
    },
    {
      id: "proj-alpha/sess-alpha/pane-a2@g1",
      project: "proj-alpha",
      agent: "codex",
      observedState: "working",
      summary: "Sample fixture: running P1 focus matrix",
      source: "fixture.snapshot",
      trustedStructuredApproval: false,
      stale: false
    }
  ])
}

function canFocusItem(item, queueStale, focusEnabled) {
  if (!focusEnabled || queueStale || !item) return false
  if (item.stale === true) return false
  return item.id !== ""
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    MAX_ITEMS: MAX_ITEMS,
    MAX_TITLE_LEN: MAX_TITLE_LEN,
    MAX_SUMMARY_LEN: MAX_SUMMARY_LEN,
    MAX_TOOLTIP_LEN: MAX_TOOLTIP_LEN,
    VERBS: VERBS,
    sanitizeText: sanitizeText,
    normalizeState: normalizeState,
    normalizeVerb: normalizeVerb,
    sanitizeItems: sanitizeItems,
    stateLabelKey: stateLabelKey,
    clampCount: clampCount,
    fixtureItems: fixtureItems,
    canFocusItem: canFocusItem
  }
}
