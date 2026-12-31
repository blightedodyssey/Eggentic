import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Modes.js" as Modes
import "Wheel.js" as Wheel

// The mode wheel. Super+E sends Omarchy's shell a toggle for it (see
// shell/hypr/borderline.lua). With no mode on, it shows every mode round a
// ring, each with its creature, and the keys in Wheel.js move, pick or close.
// With a mode on, the same key leaves that mode and nothing is shown.
//
// It is still while it is open and gone while it is closed: no timer, no
// animation, no process but mode.sh, which writes one line and ends. Square
// corners only, the theme's colours and its one font.
Item {
  id: root

  property var shell: null
  property var manifest: null

  property bool opened: false
  property int cursor: 0

  readonly property var modes: Modes.MODES
  readonly property var letters: modes.map(function(m) { return Modes.letter(m) })
  readonly property var ids: modes.map(function(m) { return m.id })
  readonly property var chosen: cursor >= 0 && cursor < modes.length ? modes[cursor] : null

  readonly property string stateHome: Quickshell.env("XDG_STATE_HOME") || ((Quickshell.env("HOME") || "") + "/.local/state")
  readonly property string script: decodeURIComponent(Qt.resolvedUrl("mode.sh").toString().replace(/^file:\/\//, ""))

  readonly property color background: Commons.Color.menu.background
  readonly property color foreground: Commons.Color.menu.text
  readonly property color line: Commons.Color.menu.border
  readonly property color accent: Commons.Color.menu.selectedText
  readonly property string fontFamily: Style.font.menuFamily

  // Sizes in whole pixels, so that no creature cell is ever blurred. The card
  // is ring * 2 + tile + a margin, about 7.8 tiles, and stays on the screen.
  readonly property int room: Math.min(panel.width, panel.height) - Style.gapsOut * 2 - Style.space(48)
  readonly property int tile: Math.max(32, Math.min(Style.space(64), Math.floor(root.room / 7.8)))
  readonly property int smallCell: Math.max(2, Math.floor((root.tile - Style.space(12)) / 8))
  readonly property int bigCell: Math.max(4, root.smallCell * 2)
  readonly property int ring: Math.round(root.tile * 3.4)
  readonly property int cardSize: root.ring * 2 + root.tile + Style.space(48)

  function open(payloadJson) {
    stateFile.reload()
    var start = Wheel.start(Wheel.current(stateFile.text(), root.ids), root.modes.length)
    if (start.action === "leave") {
      root.run(["off"])
      root.dismiss()
      return
    }
    root.cursor = start.cursor
    root.opened = true
    Qt.callLater(function() { keyCatcher.forceActiveFocus() })
  }

  function close() {
    root.opened = false
  }

  function dismiss() {
    root.opened = false
    if (root.shell && typeof root.shell.hide === "function")
      root.shell.hide((root.manifest && root.manifest.id) || "eggentic.modes")
  }

  function toggle() {
    if (root.opened) root.dismiss()
    else root.open("{}")
  }

  function run(args) {
    Quickshell.execDetached(["bash", root.script].concat(args))
  }

  function key(name, ch) {
    var next = Wheel.press(root.cursor, root.letters, name, ch)
    root.cursor = next.cursor
    if (next.action === "pick" && root.chosen) {
      root.run(["on", root.chosen.id])
      root.dismiss()
    } else if (next.action === "close") {
      root.dismiss()
    }
  }

  // Read when the key is pressed, never watched.
  FileView {
    id: stateFile
    path: root.stateHome + "/eggentic/mode"
    blockLoading: true
    printErrors: false
  }

  OverlayWindow {
    id: panel
    shown: root.opened
    WlrLayershell.namespace: "eggentic-modes"

    Rectangle {
      anchors.fill: parent
      color: Commons.Color.menu.scrim
    }

    MouseArea {
      anchors.fill: parent
      onClicked: root.dismiss()
    }

    Rectangle {
      id: card
      width: root.cardSize
      height: root.cardSize
      anchors.centerIn: parent
      radius: 0
      antialiasing: false
      color: root.background
      border.color: root.line
      border.width: Math.max(1, Style.space(2))

      MouseArea { anchors.fill: parent; onClicked: {} }

      Item {
        id: keyCatcher
        anchors.fill: parent
        focus: true

        Keys.priority: Keys.BeforeItem
        Keys.onPressed: function(event) {
          var k = event.key
          if (k === Qt.Key_Escape) root.key("escape")
          else if (k === Qt.Key_Left || k === Qt.Key_Up) root.key("prev")
          else if (k === Qt.Key_Right || k === Qt.Key_Down) root.key("next")
          else if (k === Qt.Key_Return || k === Qt.Key_Enter) root.key("enter")
          else if (/^[A-Za-z]$/.test(event.text || "")) root.key("letter", event.text)
          else return
          event.accepted = true
        }
      }

      Repeater {
        model: root.modes

        Rectangle {
          required property int index
          required property var modelData
          readonly property var at: Modes.place(index, root.modes.length)
          readonly property bool here: index === root.cursor

          width: root.tile
          height: root.tile
          x: Math.round(card.width / 2 + at.x * root.ring - root.tile / 2)
          y: Math.round(card.height / 2 + at.y * root.ring - root.tile / 2)
          radius: 0
          antialiasing: false
          color: "transparent"
          border.color: here ? root.accent : root.line
          border.width: here ? Math.max(2, Style.space(3)) : 1

          PixelArt {
            anchors.centerIn: parent
            rows: parent.modelData.creature
            cell: root.smallCell
            color: parent.here ? root.accent : root.foreground
            secondColor: parent.here ? root.foreground : root.accent
          }

          MouseArea {
            anchors.fill: parent
            onClicked: { root.cursor = parent.index; root.key("enter") }
          }
        }
      }

      Column {
        anchors.centerIn: parent
        spacing: Style.space(10)
        width: Math.round(root.ring * 1.5)

        PixelArt {
          anchors.horizontalCenter: parent.horizontalCenter
          rows: root.chosen ? root.chosen.creature : []
          cell: root.bigCell
          color: root.accent
          secondColor: root.foreground
        }

        PlainText {
          width: parent.width
          horizontalAlignment: Text.AlignHCenter
          text: root.chosen ? root.chosen.name : ""
          color: root.foreground
          font.family: root.fontFamily
          font.pixelSize: Style.font.title
        }

        PlainText {
          width: parent.width
          horizontalAlignment: Text.AlignHCenter
          text: root.chosen ? root.chosen.group : ""
          color: root.accent
          font.family: root.fontFamily
          font.pixelSize: Style.font.body
        }

        PlainText {
          width: parent.width
          horizontalAlignment: Text.AlignHCenter
          text: "arrows or a letter  ·  Enter turns it on  ·  Esc"
          color: root.foreground
          opacity: 0.7
          font.family: root.fontFamily
          font.pixelSize: Style.font.bodySmall
        }
      }
    }
  }
}
