import QtQuick
import Quickshell
import Quickshell.Io
import "Creatures.js" as Creatures

// The creature that hatches from the bar's egg, once a login.
//
// Nothing happens while the desktop comes up: only a few seconds after the bar
// is there does it ask `eggentic-egg today` once, which hatches the creature of
// this login if there is none yet. A hatch that just happened plays as three
// frames, the whole egg, the crack and the open shell, and then the creature
// stays, still. After a restart of the bar the creature is just there. Without
// the command the egg simply stays an egg.
Item {
  id: root

  // Set by the bar: true once it is a live bar, never in a preview.
  property bool live: false
  // The height it may take. Cells are whole pixels, so it can come out smaller.
  property real room: 8
  // The bar's text colour and the theme's accent.
  property color textColor: "transparent"
  property color accentColor: textColor
  // While something needs the person, the whole drawing takes one colour.
  property bool alert: false
  property color alertColor: textColor
  // How long after the bar is up it asks.
  property int delay: 4000

  // The creature once it is out, "" before.
  property string creature: ""
  // The frame of the hatch on show, or -1.
  property int frame: -1
  property string coming: ""
  property bool asked: false

  // Shown instead of the egg from the first frame on.
  readonly property bool showing: frame >= 0 || creature !== ""
  readonly property var rows: frame >= 0 ? Creatures.frame(frame) : Creatures.rows(creature)
  readonly property bool hatchedOut: frame < 0 && creature !== ""
  readonly property int cell: Creatures.cellSize(rows, room)

  implicitWidth: Creatures.width(rows) * cell
  implicitHeight: rows.length * cell
  visible: showing

  function heard(text) {
    var t = Creatures.parseToday(text, Date.now())
    if (!t.ok) return
    if (t.fresh) {
      root.coming = t.name
      root.frame = 0
    } else {
      root.creature = t.name
    }
  }

  // The frames swap the egg's colours for the creature's: the shell is the text
  // colour with accent cheeks, the creature the accent with details in the text
  // colour.
  Repeater {
    model: Creatures.cells(root.rows)

    Rectangle {
      required property var modelData
      x: modelData.x * root.cell
      y: modelData.y * root.cell
      width: root.cell
      height: root.cell
      antialiasing: false
      color: root.alert ? root.alertColor
        : (modelData.second === root.hatchedOut ? root.textColor : root.accentColor)
    }
  }

  // Runs once, a few seconds after the bar is up, and never again.
  Timer {
    interval: root.delay
    running: root.live && !root.asked
    onTriggered: {
      root.asked = true
      asker.running = true
    }
  }

  Process {
    id: asker
    command: [(Quickshell.env("HOME") || "") + "/.local/bin/eggentic-egg", "today"]
    stdout: StdioCollector { onStreamFinished: root.heard(text) }
  }

  // A command that hangs must not keep a process around.
  Timer {
    interval: 5000
    running: asker.running
    onTriggered: asker.signal(9)
  }

  // Runs only during the hatch: three frames, then it stops.
  Timer {
    interval: Creatures.FRAME_MS
    repeat: true
    running: root.frame >= 0
    onTriggered: {
      if (root.frame + 1 < Creatures.FRAMES.length) {
        root.frame++
      } else {
        root.creature = root.coming
        root.frame = -1
      }
    }
  }
}
