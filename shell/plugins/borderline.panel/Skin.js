// What the panel takes from the skin that is on (`eggentic-theme skin`, see
// theme/SKINS.md): its colours, words, frames and creatures. It comes from one
// small file, and without a good one the panel looks as it does in any theme.
// Free of Qt, so that Node tests can check it.

var STATES = ["working", "waiting", "done", "stuck", "asleep"]
var COLORS = ["panel", "text", "muted", "accent", "edge", "needs", "needs_text"]

function isPlace(v, end) {
  return typeof v === "string" && v.length < 1024 && v[0] === "/" && v.indexOf("/../") === -1 && v.slice(-end.length) === end
}

// The skin in the file's text, or null.
function parse(text) {
  var v = null
  try {
    v = JSON.parse(String(text))
  } catch (e) {}
  if (!v || typeof v !== "object" || v.format !== 1) return null
  var colors = v.colors || {}, card = v.card || {}, font = v.font || {}, creatures = v.creatures || {}, lines = v.lines || {}
  if (!COLORS.every(function(k) { return /^#[0-9a-f]{6}$/.test(colors[k]) })) return null
  if (!isPlace(card.file, ".png") || !isPlace(card.needs_file, ".png")) return null
  if (!(card.corner >= 4 && card.corner <= 64)) return null
  if (!isPlace(font.file, ".otf") && !isPlace(font.file, ".ttf")) return null
  if (!(font.size >= 6 && font.size <= 32)) return null
  var names = Object.keys(creatures).sort()
  if (names.length === 0) return null
  if (!names.every(function(n) { return STATES.every(function(s) { return creatures[n] && isPlace(creatures[n][s], ".png") }) })) return null
  if (!STATES.every(function(s) { return Array.isArray(lines[s]) && lines[s].length > 0 })) return null
  return { colors: colors, card: card, font: font, creatures: creatures, names: names, lines: lines, own: v.creature_lines || {}, letters: v.sleep_rows >= 1 && v.sleep_rows <= 23 ? Math.floor(v.sleep_rows) : 0 }
}

// A number for a text, always the same one.
function hash(text) {
  var h = 2166136261
  for (var i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619)
  return h >>> 0
}

// The same, but for texts that differ only at the end the numbers are far apart.
function number(text) {
  var n = hash(text)
  n = Math.imul(n ^ n >>> 16, 0x85ebca6b)
  n = Math.imul(n ^ n >>> 13, 0xc2b2ae35)
  return (n ^ n >>> 16) >>> 0
}

// How an agent's creature is drawn. A state nobody knows is not acted out: the
// creature sleeps, and the card greys it.
function stateOf(item) {
  if (item && item.isApproval === true) return "waiting"
  switch (item ? item.observedState : "") {
    case "blocked": return "waiting"
    case "working": return "working"
    case "done": return "done"
    default: return "asleep"
  }
}

// The same agent has the same creature, today and after a restart. Each name
// has a number for the agent, and the highest wins. So a skin with one creature
// more or less changes only the agents that have that one.
function creatureOf(skin, id) {
  var best = "", most = -1
  skin.names.forEach(function(name) {
    var n = number(name + "\n" + id)
    if (n > most) {
      best = name
      most = n
    }
  })
  return best
}

function pictureOf(skin, id, state) {
  return url(skin.creatures[creatureOf(skin, id)][state])
}

// What the creature says, "" when it says nothing. It stays the same while the
// agent's state does. A creature that has lines of its own says those.
function lineOf(skin, item) {
  if (!item || item.observedState === "unknown") return ""
  var state = stateOf(item), own = skin.own[creatureOf(skin, item.id)]
  var all = own && Array.isArray(own[state]) && own[state].length > 0 ? own[state] : skin.lines[state]
  var line = String(all[hash(String(item.id) + state) % all.length])
  return line.replace(/[\u0000-\u001f<>&]/g, "").slice(0, 40)
}

// The size for the pixel font, in whole steps of the size it was drawn at.
function headingSize(skin, body) {
  return skin.font.size * Math.max(1, Math.round(body / skin.font.size))
}

function url(path) {
  return "file://" + path.split("/").map(encodeURIComponent).join("/")
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = { STATES: STATES, parse: parse, number: number, stateOf: stateOf, pictureOf: pictureOf, lineOf: lineOf, headingSize: headingSize, url: url }
}
