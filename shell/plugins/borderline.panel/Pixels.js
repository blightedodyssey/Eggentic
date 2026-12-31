// Pixel icons, drawn ahead of time. One string is one row: "#" takes the main
// colour, "+" the second one, "." stays empty. The colours come from the theme
// where the icon is shown, never from here. Free of Qt, so that Node tests can
// check them.

var ICONS = {
  // Border-line's mark on the bar: an egg with eyes.
  egg: [
    "...##...",
    "..####..",
    ".######.",
    ".#.##.#.",
    "########",
    "#+####+#",
    "########",
    ".######.",
    "..####.."
  ],
  // Do: a prompt.
  "do": [
    "##......",
    ".##.....",
    "..##....",
    "...##...",
    "..##....",
    ".##.....",
    "##..++++",
    "........"
  ],
  // Make: a hammer.
  make: [
    ".#####..",
    "######..",
    ".#####..",
    "...##...",
    "...##...",
    "...##...",
    "...##...",
    "...++..."
  ],
  // Arrange: four tiles, one of them chosen.
  arrange: [
    "###.####",
    "###.####",
    "###.####",
    "........",
    "###.####",
    "###.++++",
    "###.++++",
    "###.++++"
  ],
  // A warning.
  warn: [
    "...##...",
    "...##...",
    "...##...",
    "...##...",
    "...##...",
    "........",
    "...##...",
    "...##..."
  ],
  // A card with a plain question.
  ask: [
    "..####..",
    ".##..##.",
    ".....##.",
    "....##..",
    "...##...",
    "...##...",
    "........",
    "...##..."
  ],
  // A card that is still at work: an hourglass that stands still.
  busy: [
    "########",
    ".#....#.",
    "..#++#..",
    "...##...",
    "...##...",
    "..#..#..",
    ".#.++.#.",
    "########"
  ],
  // A card that is finished.
  done: [
    ".......#",
    "......##",
    ".....##.",
    "#...##..",
    "##.##...",
    ".###....",
    "..#....."
  ],
  // A card with nothing to do.
  rest: [
    "####....",
    "...#....",
    "..#.....",
    ".#......",
    "####.###",
    "......#.",
    ".....#..",
    "....####"
  ]
}

function has(name) {
  return Object.prototype.hasOwnProperty.call(ICONS, name)
}

function rows(name) {
  return has(name) ? ICONS[name] : []
}

function width(name) {
  var r = rows(name)
  return r.length > 0 ? r[0].length : 0
}

function height(name) {
  return rows(name).length
}

// The filled cells as {x, y, second}, in reading order.
function cells(name) {
  var out = []
  var r = rows(name)
  for (var y = 0; y < r.length; y++) {
    for (var x = 0; x < r[y].length; x++) {
      var c = r[y].charAt(x)
      if (c === "#" || c === "+") out.push({ x: x, y: y, second: c === "+" })
    }
  }
  return out
}

// How big one cell is, in whole pixels, so that no cell is ever blurred: as
// many as fit into the given height, and at least one.
function cellSize(name, room) {
  var h = height(name)
  if (h === 0) return 1
  return Math.max(1, Math.floor(room / h))
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = { ICONS: ICONS, has: has, rows: rows, width: width, height: height, cells: cells, cellSize: cellSize }
}
