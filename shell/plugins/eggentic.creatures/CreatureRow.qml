import QtQuick
import qs.Commons
import "Skin.js" as Skin
import "Stand.js" as Stand

// The creatures side by side, from the right. The one that speaks has its
// bubble at its left, when there is room for it.
Item {
  id: root

  required property var skin
  property string family: ""
  property int scaling: 1
  property var shown: []
  property int more: 0
  property var speaking: null
  property bool moving: false

  readonly property int side: Stand.CELL * scaling
  readonly property int space: width - side * (shown.length + (more > 0 ? 1 : 0))

  Row {
    anchors.right: parent.right
    anchors.bottom: parent.bottom
    height: root.side

    // How many are not here.
    Item {
      visible: root.more > 0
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

    // By number, so that a creature stays when only its state changes.
    Repeater {
      model: root.shown.length

      Row {
        id: spot
        required property int index
        readonly property var one: root.shown[index] || null
        readonly property string file: one !== null ? Skin.pictureOf(root.skin, one.id, one.state) : ""
        readonly property bool speaks: one !== null && root.speaking !== null && root.speaking.key === one.key

        Item {
          visible: spot.speaks && line.text !== "" && line.fullWidth + 6 <= root.space && line.implicitHeight <= root.side
          width: line.fullWidth + 6
          height: root.side
          Paper {
            id: line
            skin: root.skin
            family: root.family
            text: spot.speaks ? Skin.lineOf(root.skin, root.speaking.item) : ""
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

        // A new state goes to and fro with the old one, twice and within a
        // second. Then all is still.
        Item {
          id: figure
          width: root.side
          height: root.side
          property string was: ""
          property string key: ""
          property string old: ""
          property int turns: 0

          function change() {
            var same = spot.one !== null && spot.one.key === key
            old = same ? was : ""
            turns = same && root.moving && old !== "" && spot.one.state !== "asleep" ? 4 : 0
            key = spot.one !== null ? spot.one.key : ""
            was = spot.file
          }
          Component.onCompleted: change()
          Connections {
            target: spot
            function onFileChanged() { figure.change() }
          }
          Timer {
            interval: 200
            repeat: true
            running: figure.turns > 0
            onTriggered: figure.turns--
          }

          Image {
            anchors.fill: parent
            source: spot.file
            visible: figure.turns % 2 === 0
            smooth: false
            opacity: spot.one !== null && spot.one.grey ? 0.45 : 1
          }
          Image {
            anchors.fill: parent
            source: figure.turns > 0 ? figure.old : ""
            visible: figure.turns % 2 === 1
            smooth: false
          }
        }
      }
    }
  }
}
