// The panel as a notification centre that runs from the keyboard alone: which
// key does what, which card is chosen, which are dismissed, and how each kind
// of card looks. Free of Qt, so that Node tests can check it.
//
// Nothing here answers an agent. A card that asks for a yes is answered in the
// agent's own window; the panel only shows it, moves to it and hides it.

// Qt's key codes and modifier bits, as Qt.Key_* and Qt.*Modifier give them.
var KEY = {
  ESCAPE: 0x01000000, TAB: 0x01000001, BACKTAB: 0x01000002, BACKSPACE: 0x01000003,
  RETURN: 0x01000004, ENTER: 0x01000005, DELETE: 0x01000007, HOME: 0x01000010,
  END: 0x01000011, UP: 0x01000013, DOWN: 0x01000015, SPACE: 0x20,
  B: 0x42, D: 0x44, G: 0x47, J: 0x4a, K: 0x4b, Q: 0x51, R: 0x52, U: 0x55
}
var CTRL = 0x04000000, ALT = 0x08000000, META = 0x10000000

var KEYMAP = {}
KEYMAP[KEY.DOWN] = "down"
KEYMAP[KEY.J] = "down"
KEYMAP[KEY.TAB] = "down"
KEYMAP[KEY.UP] = "up"
KEYMAP[KEY.K] = "up"
KEYMAP[KEY.BACKTAB] = "up"
KEYMAP[KEY.HOME] = "first"
KEYMAP[KEY.END] = "last"
KEYMAP[KEY.RETURN] = "read"
KEYMAP[KEY.ENTER] = "read"
KEYMAP[KEY.SPACE] = "read"
KEYMAP[KEY.D] = "dismiss"
KEYMAP[KEY.DELETE] = "dismiss"
KEYMAP[KEY.BACKSPACE] = "dismiss"
KEYMAP[KEY.U] = "undo"
KEYMAP[KEY.G] = "go"
KEYMAP[KEY.B] = "back"
KEYMAP[KEY.R] = "refresh"
KEYMAP[KEY.Q] = "close"
KEYMAP[KEY.ESCAPE] = "close"

// What a key does in the panel, or "" for nothing. With Ctrl, Alt or Super held
// it does nothing here, so the desktop's own shortcuts stay the desktop's.
function keyAction(key, modifiers) {
  if ((Number(modifiers) & (CTRL | ALT | META)) !== 0) return ""
  return Object.prototype.hasOwnProperty.call(KEYMAP, key) ? KEYMAP[key] : ""
}

// The hints under the cards, as the keys to press and a string key for what
// they do. Those that would do nothing now are left out.
function hints(state) {
  var s = state || {}
  var out = []
  if (s.count > 1) out.push({ keys: "\u2191\u2193", what: "keys.move" })
  if (s.count > 0) {
    out.push({ keys: "Enter", what: s.reading ? "keys.fold" : "keys.read" })
    out.push({ keys: "D", what: "keys.dismiss" })
  }
  if (s.hidden > 0) out.push({ keys: "U", what: "keys.undo" })
  if (s.canGo) out.push({ keys: "G", what: "keys.go" })
  if (s.canGoBack) out.push({ keys: "B", what: "keys.back" })
  out.push({ keys: "R", what: "keys.refresh" })
  out.push({ keys: "Esc", what: "keys.close" })
  return out
}

// "yes": it asks for a yes; "question": it has a plain question; "working":
// it is at work and needs nothing; "done" and "rest": nothing to do.
function cardKind(item) {
  if (!item) return "rest"
  if (item.isApproval === true) return "yes"
  switch (item.observedState) {
    case "blocked": return "question"
    case "working": return "working"
    case "done": return "done"
    default: return "rest"
  }
}

var ICON = { yes: "warn", question: "ask", working: "busy", done: "done", rest: "rest" }

function iconOf(item) {
  return ICON[cardKind(item)]
}

// What reading a card adds, as a string key.
function readKey(item) {
  var kind = cardKind(item)
  return kind === "yes" || kind === "question" || kind === "working" ? "read." + kind : "read.other"
}

// One card as it is now. When anything about it changes, it is a new
// notification, and a dismissed one comes back.
function markOf(item) {
  if (!item) return ""
  return [item.key || item.id, item.observedState, item.isApproval === true ? "yes" : "", item.summary].join("\u0001")
}

function isDismissed(item, dismissed) {
  return !!dismissed && Object.prototype.hasOwnProperty.call(dismissed, markOf(item))
}

function visible(items, dismissed) {
  if (!Array.isArray(items)) return []
  return items.filter(function(item) { return !isDismissed(item, dismissed) })
}

function hiddenCount(items, dismissed) {
  return Array.isArray(items) ? items.length - visible(items, dismissed).length : 0
}

// A new set with one more card in it; the old one stays as it was, so QML sees
// the change.
function dismiss(dismissed, item) {
  var out = {}
  for (var k in dismissed) if (Object.prototype.hasOwnProperty.call(dismissed, k)) out[k] = true
  var mark = markOf(item)
  if (mark !== "") out[mark] = true
  return out
}

// Only marks of cards that are still there, so the set never grows and a card
// that changed comes back.
function prune(items, dismissed) {
  var out = {}
  if (!Array.isArray(items)) return out
  for (var i = 0; i < items.length; i++) {
    if (isDismissed(items[i], dismissed)) out[markOf(items[i])] = true
  }
  return out
}

// Where the choice is: on the card with that key while it is there, else at the
// same place in the list, and -1 for no cards.
function chosenIndex(items, key, fallback) {
  var n = Array.isArray(items) ? items.length : 0
  if (n === 0) return -1
  for (var i = 0; i < n; i++) if ((items[i].key || items[i].id) === key) return i
  var at = Number(fallback)
  if (!isFinite(at)) at = 0
  return Math.max(0, Math.min(n - 1, Math.floor(at)))
}

// The next choice for a move. It stops at the ends and never wraps around.
function moved(count, index, action) {
  if (count <= 0) return -1
  var at = Math.max(0, Math.min(count - 1, index))
  if (action === "down") return Math.min(count - 1, at + 1)
  if (action === "up") return Math.max(0, at - 1)
  if (action === "first") return 0
  if (action === "last") return count - 1
  return at
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    KEY: KEY, CTRL: CTRL, ALT: ALT, META: META, KEYMAP: KEYMAP, ICON: ICON,
    keyAction: keyAction, hints: hints, cardKind: cardKind, iconOf: iconOf, readKey: readKey,
    markOf: markOf, isDismissed: isDismissed, visible: visible, hiddenCount: hiddenCount,
    dismiss: dismiss, prune: prune, chosenIndex: chosenIndex, moved: moved
  }
}
