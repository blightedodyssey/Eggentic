// What the keys do on the mode wheel, free of Qt so that Node tests can walk
// the whole keyboard flow. Only one mode is on at a time.
//
//   The wheel's key, no mode on   the wheel opens on the first mode
//   The wheel's key, a mode on    that mode is left, and no wheel opens
//   Left or Up / Right or Down    one mode back / on, round the ring
//   A letter                      the next mode whose name starts with it
//   Enter                         that mode goes on and the wheel closes
//   Escape                        the wheel closes and nothing changes
//
// The wheel's key pressed again while it is open closes it too: Hyprland sends
// it to the shell, which hides the wheel, so it never reaches press().

// What the wheel's key does, from the mode that is on now ("" for none).
function start(current, count) {
  if (current !== "") return { action: "leave", cursor: -1 }
  return { action: "show", cursor: count > 0 ? 0 : -1 }
}

// The next index whose letter is the one pressed, after the cursor and round
// the ring, or the cursor itself when no mode has it.
function nextWithLetter(letters, cursor, ch) {
  var n = letters.length
  for (var step = 1; step <= n; step++) {
    var i = ((cursor < 0 ? -1 : cursor) + step + n) % n
    if (letters[i] === ch) return i
  }
  return cursor
}

// key is one of "prev", "next", "enter", "escape", "letter" (with ch) or
// anything else, which does nothing. letters are the modes' first letters in
// ring order. Gives the new cursor and what to do: "" (stay), "pick" or "close".
function press(cursor, letters, key, ch) {
  var n = letters.length
  if (key === "escape") return { cursor: cursor, action: "close" }
  if (n === 0) return { cursor: -1, action: "" }
  if (cursor < 0 || cursor >= n) cursor = 0
  if (key === "prev") return { cursor: (cursor - 1 + n) % n, action: "" }
  if (key === "next") return { cursor: (cursor + 1) % n, action: "" }
  if (key === "enter") return { cursor: cursor, action: "pick" }
  if (key === "letter" && typeof ch === "string" && ch.length === 1)
    return { cursor: nextWithLetter(letters, cursor, ch.toLowerCase()), action: "" }
  return { cursor: cursor, action: "" }
}

// The mode that is on, from the state file's text: one id on the first line,
// and only one of the known ones counts.
function current(text, ids) {
  var first = String(text || "").split("\n")[0].trim()
  return ids.indexOf(first) !== -1 ? first : ""
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = { start: start, press: press, current: current, nextWithLetter: nextWithLetter }
}
