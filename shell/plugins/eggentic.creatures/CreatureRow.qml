import QtQuick
import "Skin.js" as Skin
import "Stand.js" as Stand

// The creatures side by side, from the right. The one that speaks has its
// bubble at its left, when there is room for it. Each has a place, a rhythm and
// habits of its own (Stand.js), so that they are not a row of machines.
Item {
  id: root

  required property var skin
  property string family: ""
  property int scaling: 1
  property var shown: []
  property int more: 0
  property var speaking: null
  property string place: ""
  property bool moving: false

  readonly property int side: Stand.CELL * scaling
  readonly property int speaks: speaking !== null ? shown.findIndex(c => c.key === root.speaking.key) : -1
  readonly property int free: width - side * (shown.length + (more > 0 ? 1 : 0))
  readonly property bool fits: speaks >= 0 && line.text !== "" && line.fullWidth + 6 <= free && line.implicitHeight <= side
  readonly property var places: Stand.line(shown, more, width, scaling, fits ? speaks : -1, line.fullWidth + 6)

  // By key, so that nobody else moves or starts again when one comes or goes.
  ListModel { id: keys }
  function sort() {
    for (var i = keys.count - 1; i >= 0; i--)
      if (!shown.some(c => c.key === keys.get(i).key)) keys.remove(i)
    for (var j = 0; j < shown.length; j++)
      if (j >= keys.count || keys.get(j).key !== shown[j].key) keys.insert(j, { key: shown[j].key })
  }
  // The places come from who is shown, so they are right by then.
  onPlacesChanged: sort()
  Component.onCompleted: sort()

  // The window has moved: each lands in its own time.
  onPlaceChanged: {
    for (var i = 0; i < crowd.count; i++) if (crowd.itemAt(i)) crowd.itemAt(i).start("land")
  }

  // Now and then one of them does something small. One clock for all, and
  // nothing runs in between.
  Timer {
    interval: 8000
    repeat: true
    running: root.moving && root.shown.length > 0
    onTriggered: {
      interval = 5000 + Math.random() * 10000
      var able = root.shown.filter(c => Stand.habit(c, 0) !== "")
      if (able.length === 0) return
      var one = able[Math.floor(Math.random() * able.length)]
      crowd.itemAt(root.shown.indexOf(one)).start(Stand.habit(one, Math.random()))
    }
  }

  // The others step aside first.
  Timer { id: aside; interval: 450 }
  onSpeaksChanged: if (speaks >= 0 && moving) aside.restart()

  // How many are not here.
  Item {
    visible: root.more > 0
    x: root.width - root.places.end - root.side
    y: root.height - root.side
    width: root.side
    height: root.side
    Paper {
      skin: root.skin
      family: root.family
      text: "+" + root.more
      width: fullWidth
      height: implicitHeight
      anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom }
    }
  }

  Item {
    visible: root.fits && !aside.running
    x: root.fits && root.speaking !== null ? root.width - root.places.at[root.speaking.key] - root.side - width : 0
    y: root.height - root.side
    width: line.fullWidth + 6
    height: root.side
    Paper {
      id: line
      skin: root.skin
      family: root.family
      text: root.speaks >= 0 ? Skin.lineOf(root.skin, root.speaking.item) : ""
      width: fullWidth
      height: implicitHeight
      anchors.verticalCenter: parent.verticalCenter
    }
    // The way to its mouth.
    Rectangle {
      x: line.width
      anchors.verticalCenter: parent.verticalCenter
      width: 4
      height: 4
      color: root.skin.colors.edge
    }
  }

  // One picture. A sleeper has its letters in the upper rows, and its body is
  // drawn apart from them: a letter must not turn.
  component Drawing: Item {
    id: drawing
    property string file: ""
    property string pose: ""
    property bool toLeft: false
    property bool low: false
    property int lift: 0
    readonly property int rows: pose === "asleep" ? root.skin.letters : 0

    Image {
      readonly property int skip: drawing.rows + (drawing.low ? 1 : 0)
      y: skip * root.scaling
      width: root.side
      height: root.side - y
      source: drawing.file
      sourceClipRect: Qt.rect(0, drawing.rows, Stand.CELL, Stand.CELL - drawing.rows)
      mirror: Stand.turned(drawing.pose, drawing.toLeft, drawing.rows)
      smooth: false
    }
    Image {
      visible: drawing.rows > 0
      y: -drawing.lift * root.scaling
      width: root.side
      height: drawing.rows * root.scaling
      source: drawing.rows > 0 ? drawing.file : ""
      sourceClipRect: Qt.rect(0, 0, Stand.CELL, drawing.rows)
      smooth: false
    }
  }

  Repeater {
    id: crowd
    model: keys

    Item {
      id: figure
      required property string key
      readonly property int number: root.shown.findIndex(c => c.key === figure.key)
      readonly property var one: number >= 0 ? root.shown[number] : null
      readonly property var nature: one !== null ? one.nature : null
      readonly property string file: one !== null ? Skin.pictureOf(root.skin, one.id, one.state) : ""
      readonly property string pose: one !== null ? one.state : ""

      property string wasFile: ""
      property string wasPose: ""
      property string playing: ""
      property var frames: []
      property int step: 0
      readonly property var now: root.moving && step < frames.length ? frames[step] : Stand.STILL

      // Coming and changing matter more than a landing or a habit.
      function start(name) {
        if (!root.moving || one === null) return
        if ((name !== "rise" && name !== "change") && step < frames.length && (playing === "rise" || playing === "change")) return
        playing = name
        frames = Stand.play(name, one)
        step = 0
      }
      function change() {
        if (one === null) return
        if (before.file !== "" && pose !== "asleep") {
          wasFile = before.file
          wasPose = before.pose
          start("change")
        } else frames = []
        before = { file: file, pose: pose }
      }
      property var before: ({ file: "", pose: "" })
      onFileChanged: if (before.file !== "" && before.file !== file) change()
      Component.onCompleted: {
        before = { file: file, pose: pose }
        start("rise")
      }

      Timer {
        interval: Math.max(1, figure.now.ms)
        repeat: true
        running: root.moving && figure.step < figure.frames.length
        onTriggered: figure.step++
      }

      // Counted from the right, so that they stay when the window gets wider.
      property real away: root.places.at[key] || 0
      Behavior on away {
        enabled: root.moving
        SequentialAnimation {
          PauseAnimation { duration: figure.nature !== null ? figure.nature.late / 3 : 0 }
          NumberAnimation { duration: 230 }
        }
      }

      // Nobody stands before the one that needs the person.
      z: pose === "waiting" || pose === "stuck" ? 1 : 0
      x: root.width - root.side + (now.over - Math.round(away / root.scaling)) * root.scaling
      y: root.height - root.side + now.down * root.scaling
      width: root.side
      height: root.side

      Drawing {
        visible: !figure.now.old
        file: figure.file
        pose: figure.pose
        toLeft: figure.nature !== null && figure.nature.left !== figure.now.turn
        low: figure.now.low
        lift: figure.nature !== null ? figure.nature.high + figure.now.drift : 0
        opacity: figure.one !== null && figure.one.grey ? 0.45 : 1
      }
      Drawing {
        visible: figure.now.old
        file: figure.now.old ? figure.wasFile : ""
        pose: figure.wasPose
        toLeft: figure.nature !== null && figure.nature.left
        lift: figure.nature !== null ? figure.nature.high : 0
      }
    }
  }
}
