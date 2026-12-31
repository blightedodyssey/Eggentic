// The creatures that hatch from the egg in the bar, drawn ahead of time, and
// the frames of the hatch. One string is one row: "#" takes the main colour, "+"
// the second, "." stays empty. The creatures wear the theme's accent with its
// text colour for the details; the frames are the bar's egg, in the bar's text
// colour with the accent. The same drawings are in internal/egg/creatures.go,
// and a Go test keeps the two the same, so change both. Free of Qt, so that Node
// tests can check it.

// art:begin
var CREATURES = [
  {
    "name": "Bytebat",
    "rows": [
      "..#....#..",
      "..######..",
      "#.#.##.#.#",
      "##########",
      "####++####",
      "###++++###",
      ".#.####.#.",
      "...####...",
      "...#..#..."
    ]
  },
  {
    "name": "Kernel Kit",
    "rows": [
      "#.....#...",
      "##...##...",
      "#######...",
      "#.###.#..#",
      "+#####+..#",
      "#######.#.",
      "########..",
      "#######...",
      "#.#..#.#.."
    ]
  },
  {
    "name": "Debuggle",
    "rows": [
      "..#...#..",
      "..+++++..",
      "..+.+.+..",
      ".###.###.",
      "##.#.#.##",
      "####.####",
      "#.##.##.#",
      ".###.###.",
      "..#...#.."
    ]
  },
  {
    "name": "Squidlet",
    "label": "Inky",
    "rows": [
      "...###...",
      ".#######.",
      "#########",
      "##.###.##",
      "#+#####+#",
      ".#######.",
      ".#.#.#.#.",
      "#..#..#..",
      ".#..#..#."
    ]
  },
  {
    "name": "Gloop",
    "rows": [
      "....##....",
      "...####...",
      "..######..",
      ".##.##.##.",
      ".########.",
      "#+######+#",
      "##########",
      "##########",
      ".#.####.#."
    ]
  },
  {
    "name": "Hoot Loop",
    "rows": [
      "#.......#",
      "##.....##",
      "#########",
      "#..###..#",
      "#..#+#..#",
      "#########",
      "#+++++++#",
      ".#+++++#.",
      "..#...#.."
    ]
  },
  {
    "name": "Daemon",
    "rows": [
      "..####....",
      ".######...",
      "##.##.##..",
      "########..",
      "#+#..#+###",
      "########..",
      ".#######..",
      "..######..",
      "....#####."
    ]
  },
  {
    "name": "Frogram",
    "rows": [
      ".###..###.",
      ".#.#..#.#.",
      "##########",
      "#+######+#",
      "##########",
      ".#++++++#.",
      ".########.",
      "##.####.##",
      "#..#..#..#"
    ]
  },
  {
    "name": "Bitbot",
    "rows": [
      "....+....",
      "....#....",
      ".#######.",
      ".#.###.#.",
      ".#######.",
      ".##+++##.",
      "#.#####.#",
      "#.#####.#",
      "..#...#.."
    ]
  },
  {
    "name": "Forkfox",
    "rows": [
      "#...#.....",
      "##.##.....",
      "#####...##",
      "#.#.#..###",
      "+###+.####",
      ".###.####.",
      ".########.",
      ".#######..",
      ".#.#.#.#.."
    ]
  },
  {
    "name": "Rubber Duck",
    "rows": [
      "..###.....",
      ".#####....",
      ".##.##....",
      "++#####...",
      "..#####..#",
      ".########.",
      "##########",
      "#########.",
      ".#######.."
    ]
  },
  {
    "name": "Dragling",
    "rows": [
      ".+....+...",
      ".######...",
      "##.##.#...",
      "########..",
      ".+####...+",
      "..######+#",
      ".#++++###.",
      ".#++++##..",
      "..#..#...."
    ]
  },
  {
    "name": "Patch",
    "rows": [
      ".#####....",
      "####++#...",
      "##.#.+#...",
      "###+###..#",
      "#######.##",
      "#.#######.",
      ".####+#+#.",
      ".########.",
      ".#.#..#.#."
    ]
  }
]

var FRAMES = [
    [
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
    [
      "...##...",
      "..##.#..",
      ".####.#.",
      ".#.##.#.",
      "######.#",
      "#+###.+#",
      "######.#",
      ".######.",
      "..####.."
    ],
    [
      "##......",
      "###.....",
      ".###....",
      "........",
      "........",
      "#..#.#.#",
      "##.#.###",
      "########",
      ".######."
    ]
]
// art:end

// How long one frame of the hatch stays, in milliseconds. The hatch is the
// three frames and then the creature, and after that nothing moves.
var FRAME_MS = 260

// A hatch counts as one that is happening now, and is shown frame by frame,
// when it is at most this old. Otherwise the creature is just there, as after a
// restart of the bar.
var FRESH_MS = 15000

function find(name) {
  for (var i = 0; i < CREATURES.length; i++) if (CREATURES[i].name === name) return CREATURES[i]
  return null
}

function has(name) {
  return find(name) !== null
}

// The name people see: the label where there is one, and the id otherwise.
function label(name) {
  var c = find(name)
  return c !== null && typeof c.label === "string" ? c.label : name
}

function rows(name) {
  var c = find(name)
  return c !== null ? c.rows : []
}

function frame(i) {
  return i >= 0 && i < FRAMES.length ? FRAMES[i] : []
}

function width(r) {
  var w = 0
  for (var i = 0; i < r.length; i++) if (r[i].length > w) w = r[i].length
  return w
}

// The filled cells as {x, y, second}, in reading order.
function cells(r) {
  var out = []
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
function cellSize(r, room) {
  if (r.length === 0) return 1
  return Math.max(1, Math.floor(room / r.length))
}

// What `eggentic-egg today` said, as {ok, name, fresh}. Anything else than one
// line of JSON with a known creature counts as no answer, so the egg stays.
function parseToday(text, now) {
  var out = { ok: false, name: "", fresh: false }
  var t
  try {
    t = JSON.parse(String(text).trim())
  } catch (e) {
    return out
  }
  if (t === null || typeof t !== "object" || typeof t.name !== "string" || !has(t.name)) return out
  if (typeof t.at !== "number" || !isFinite(t.at)) return out
  out.ok = true
  out.name = t.name
  out.fresh = now - t.at >= -5000 && now - t.at <= FRESH_MS
  return out
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    CREATURES: CREATURES, FRAMES: FRAMES, FRAME_MS: FRAME_MS, FRESH_MS: FRESH_MS,
    find: find, has: has, label: label, rows: rows, frame: frame, width: width, cells: cells,
    cellSize: cellSize, parseToday: parseToday
  }
}
