// Which creatures are on the screen, where they stand and who speaks. Free of
// Qt, so that Node tests can check it. Windows and monitors are as Hyprland
// tells them (`hyprctl clients -j` and `monitors -j`).

var CELL = 24 // a drawing's side, in its own pixels
var MOST = 6 // creatures at once
var APP = "org.omarchy.borderline"
// What a skin draws around a window: the frame, and above it the title strip.
var FRAME = 9
var STRIP = 27
var LETTER = 8 // at most, of the title in the strip
var FLOOR = 16 // from the lower edge of the room to the feet

var RANK = { waiting: 0, stuck: 0, working: 1, done: 2, asleep: 3 }

// The states of the agents as creatures. While the service is gone or behind,
// nobody knows what they do: they sleep, grey. `stateOf` is Skin.js's.
function cast(items, lost, stateOf) {
  return (items || []).map(function(item) {
    var unknown = lost || item.observedState === "unknown"
    return { key: item.key, id: item.id, item: item, state: unknown ? "asleep" : stateOf(item), grey: unknown }
  })
}

// How many places the row needs: one more for the sign when some stay away.
function wanted(count) {
  return count > MOST ? MOST + 1 : count
}

// Those that fit in so many places, and how many stay away. Who needs the
// person is chosen first. Each keeps its place in the row, whatever it does.
function crew(all, slots) {
  var room = Math.min(MOST, slots)
  if (all.length > room) room = Math.max(1, Math.min(MOST, slots - 1))
  if (slots < 1) room = 0
  var chosen = all.slice().sort(function(a, b) { return RANK[a.state] - RANK[b.state] || order(a, b) }).slice(0, room)
  return { shown: chosen.sort(order), more: slots > room ? all.length - chosen.length : 0 }
}

function order(a, b) {
  return a.key < b.key ? -1 : a.key > b.key ? 1 : 0
}

// Who speaks now: one that began to work, was done or needs the person since
// `before` (key to state). `speaking` is the one that speaks already: it is
// interrupted only by something at least as important. Null when nobody starts.
function speaker(before, shown, speaking) {
  var news = shown.filter(function(c) { return !c.grey && c.state !== "asleep" && before[c.key] !== c.state })
  news.sort(function(a, b) { return RANK[a.state] - RANK[b.state] })
  if (news.length === 0) return null
  return speaking && RANK[speaking.state] < RANK[news[0].state] ? null : news[0]
}

function states(before, all) {
  var now = {}
  all.forEach(function(c) { now[c.key] = c.grey ? before[c.key] : c.state })
  return now
}

function box(x, y, right, bottom) {
  return { x: x, y: y, right: right, bottom: bottom }
}

// The part of the monitor that the bar leaves free.
function free(m) {
  var turned = m.transform % 2 === 1, r = m.reserved || [0, 0, 0, 0]
  var w = Math.round((turned ? m.height : m.width) / m.scale), h = Math.round((turned ? m.width : m.height) / m.scale)
  return box(m.x + r[0], m.y + r[1], m.x + w - r[2], m.y + h - r[3])
}

// How far the frame and the strip reach above a window. One that draws its own
// has no strip.
function above(w) {
  return FRAME + (w.csd === true ? 0 : STRIP)
}

function drawn(w) {
  return box(w.at[0] - FRAME, w.at[1] - above(w), w.at[0] + w.size[0] + FRAME, w.at[1] + w.size[1] + FRAME)
}

// The widest piece of the band that no box covers.
function clear(band, boxes) {
  boxes.forEach(function(b) {
    if (b.y >= band.bottom || b.bottom <= band.y || b.x >= band.right || b.right <= band.x) return
    var left = Math.max(0, b.x - band.x), right = Math.max(0, band.right - b.right)
    band = right >= left ? box(Math.min(b.right, band.right), band.y, band.right, band.bottom) : box(band.x, band.y, b.x, band.bottom)
  })
  return band
}

// Where the row stands, or null for nowhere: { screen, floor, floating, x, y,
// width, height, scale, slots }, with x and y from the screen's own corner.
// The creatures stand at the right end of it, with their feet on its lower edge.
function place(windows, monitors, count) {
  if (!(count > 0)) return null
  var views = monitors.filter(function(m) { return m && m.width > 0 && m.scale > 0 && m.activeWorkspace }).map(function(m) {
    var special = m.specialWorkspace && m.specialWorkspace.name
    var name = special || m.activeWorkspace.name
    var here = windows.filter(function(w) {
      return w && w.at && w.size && w.workspace && w.workspace.name === name && w.monitor === m.id && w.mapped !== false && !w.hidden
    }).sort(function(a, b) { return a.focusHistoryID - b.focusHistoryID })
    // The scratchpad lies over the workspace, so a full screen can be behind it.
    var full = windows.some(function(w) { return w && w.workspace && w.workspace.name === m.activeWorkspace.name && w.monitor === m.id && w.fullscreen >= 2 })
    return { m: m, here: here, full: full || here.some(function(w) { return w.fullscreen >= 2 }), wide: here.find(function(w) { return w.fullscreen === 1 }) }
  })
  views.sort(function(a, b) { return (b.m.focused === true) - (a.m.focused === true) })

  function ours(v) {
    return v.full ? undefined : v.here.find(function(w) { return w.class === APP && (!v.wide || v.wide === w) })
  }
  var view = views.find(ours) || views[0]
  if (!view || view.full) return null
  var target = ours(view) || view.wide || view.here[0]
  if (!target) return standing(view.m, null, [], [], count)
  // A group has its tabs where the feet would be.
  if (target.grouped && target.grouped.length > 1) return null
  // Nobody tells which of two floating windows lies above, so neither is covered.
  var others = view.here.filter(function(w) { return w !== target && (!view.wide || w.pinned || w.allowedOverFullscreen) })
  var over = others.filter(function(w) { return w.floating || !target.floating })
  var behind = others.filter(function(w) { return over.indexOf(w) < 0 })
  return standing(view.m, target, over.map(drawn), behind.map(drawn), count)
}

function standing(m, target, over, behind, count) {
  var room = free(m), best = null
  var edge = target ? target.at[1] : room.bottom - FLOOR
  // The right half: the window's name is at the left.
  var left = target ? target.at[0] + target.size[0] / 2 : (room.x + room.right) / 2
  if (target && target.words) left = Math.max(left, target.at[0] + 2 * FRAME + target.words * LETTER)
  var right = target ? target.at[0] + target.size[0] : room.right - FLOOR
  if (edge > room.bottom) return null
  for (var scale = 2; scale >= 1; scale--) {
    var side = CELL * scale
    if (edge - side < room.y) continue // it would stand over the bar
    var band = clear(box(Math.ceil(Math.max(left, room.x)), edge - side, Math.floor(Math.min(right, room.right)), edge), over)
    // Above the frame it would cover what lies behind a floating window.
    var head = target ? edge - above(target) : band.y
    if (band.y < head) {
      var top = clear(box(band.x, band.y, band.right, head), behind)
      band = box(top.x, band.y, top.right, band.bottom)
    }
    var slots = Math.floor((band.right - band.x) / side)
    if (slots < 1 || (best && slots <= best.slots)) continue
    best = { screen: m.name, floor: !target, floating: !!target && target.floating === true, x: band.x - m.x, y: band.y - m.y, width: band.right - band.x, height: side, scale: scale, slots: slots }
    if (slots >= wanted(count)) break
  }
  return best
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = { CELL: CELL, MOST: MOST, FRAME: FRAME, STRIP: STRIP, cast: cast, wanted: wanted, crew: crew, speaker: speaker, states: states, free: free, place: place }
}
