// The modes of the wheel, each with its creature. This is a stand-in list: the
// real modes, their skills and their skins come later and replace it, keeping
// the same shape (id, name, group, creature). One creature row is one string:
// "#" takes the main colour, "+" the second, "." stays empty. The colours come
// from the theme, never from here. Free of Qt, so that Node tests can check it.

var GROUPS = ["THINK", "BUILD", "FIX", "ANY TIME"]

var MODES = [
  { id: "snowball", name: "Snowball", group: "THINK", creature: [
    "...##...", "..#++#..", "..####..", ".######.", "##.##.##", "########", "#+####+#", ".######."] },
  { id: "grill", name: "Grill", group: "THINK", creature: [
    "+..+..+.", ".+..+..+", "+..+..+.", "########", "#.#.#.#.", "########", ".#....#.", ".#....#."] },
  { id: "blueprint", name: "Blueprint", group: "THINK", creature: [
    "########", "#+.....#", "#.+....#", "#..+...#", "#...####", "#...#..#", "#...#..#", "########"] },
  { id: "heist", name: "Heist", group: "THINK", creature: [
    "..####..", ".######.", "########", "#++##++#", "########", ".#.##.#.", "..####..", ".##..##."] },
  { id: "showdown", name: "Showdown", group: "BUILD", creature: [
    "..####..", "########", "...##...", "..#++#..", "..####..", ".######.", "#.####.#", "..#..#.."] },
  { id: "bottleneck", name: "Bottleneck", group: "BUILD", creature: [
    "..####..", "...##...", "...##...", "..####..", ".##++##.", "########", "########", ".######."] },
  { id: "passport", name: "Passport", group: "BUILD", creature: [
    "#######.", "#.....#.", "#.+++.#.", "#.+.+.#.", "#.+++.#.", "#.....#.", "#.###.#.", "#######."] },
  { id: "html-anything", name: "HTML anything", group: "BUILD", creature: [
    "...#..#.", "..#..#..", ".#..#...", "#..#....", ".#..#...", "..#..#..", "...#..#.", "++++++++"] },
  { id: "detective", name: "Detective", group: "FIX", creature: [
    "..####..", ".#....#.", "#..++..#", "#.+..+.#", "#..++..#", ".#....#.", "..####.#", "......##"] },
  { id: "sabotage", name: "Sabotage", group: "FIX", creature: [
    ".....#+.", "....#...", "..####..", ".######.", "##.##.##", "########", "########", ".######."] },
  { id: "night-shift", name: "Night shift", group: "ANY TIME", creature: [
    "..###...", ".##.....", "##...+..", "##......", "##..+...", "##......", ".##...#.", "..####.."] },
  { id: "teach", name: "Teach", group: "ANY TIME", creature: [
    "########", "#......#", "#.++...#", "#...++.#", "#......#", "########", "...##...", "..#..#.."] },
  { id: "broke", name: "Broke", group: "ANY TIME", creature: [
    "...##...", ".######.", "##.##...", ".######.", "...##.##", ".######.", "...##...", "..+..+.."] },
  { id: "swat", name: "S.W.A.T.", group: "ANY TIME", creature: [
    "..####..", ".######.", "########", "#++++++#", "########", ".######.", "#.####.#", "#......#"] }
]

function count() { return MODES.length }

function byId(id) {
  for (var i = 0; i < MODES.length; i++) if (MODES[i].id === id) return MODES[i]
  return null
}

function indexOf(id) {
  for (var i = 0; i < MODES.length; i++) if (MODES[i].id === id) return i
  return -1
}

// The first letter of the name, as a lower-case key: S.W.A.T. is "s".
function letter(mode) {
  var m = /[A-Za-z]/.exec(mode.name)
  return m ? m[0].toLowerCase() : ""
}

// The filled cells as {x, y, second}, in reading order.
function cells(rows) {
  var out = []
  for (var y = 0; y < rows.length; y++)
    for (var x = 0; x < rows[y].length; x++) {
      var c = rows[y].charAt(x)
      if (c === "#" || c === "+") out.push({ x: x, y: y, second: c === "+" })
    }
  return out
}

// Where tile i sits on a ring of n tiles, as a fraction of the radius from the
// middle, starting at the top and going clockwise, rounded to whole pixels by
// the caller.
function place(i, n) {
  var a = -Math.PI / 2 + 2 * Math.PI * i / n
  return { x: Math.cos(a), y: Math.sin(a) }
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = { GROUPS: GROUPS, MODES: MODES, count: count, byId: byId, indexOf: indexOf, letter: letter, cells: cells, place: place }
}
