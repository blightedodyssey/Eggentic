import QtQuick
import qs.Commons
import qs.Commons as Commons

// A miniature of one space. Drag a window to move it: a tile onto another tile,
// a floating one to any place. While there is a draft, the windows are where
// the draft puts them, and an outline shows where they are now.
Rectangle {
  id: root

  required property var strings
  property var windows: []  // As they are now.
  property var after: []    // With the draft.
  property bool drafting: false
  property string chosen: ""
  property real aspect: 1.6
  property bool canDrag: true

  signal picked(string id)
  // The window's corner and the pointer, as parts of the space.
  signal dropped(string id, real x, real y, real px, real py)

  // A new picture waits while the mouse is down, or it would end the drag.
  property bool held: false
  property var shown: []
  onAfterChanged: if (!held) shown = after
  onHeldChanged: if (!held) shown = after

  height: Math.round(width / Math.max(0.5, Math.min(4, aspect)))
  radius: Style.space(8)
  color: Commons.Color.background || "#151A2C"
  border.width: 1
  border.color: Commons.Color.popups.border || "#2A3252"
  clip: true

  Item {
    id: area
    anchors.fill: parent
    anchors.margins: Style.space(3)

    Repeater {
      model: root.drafting ? root.windows : []

      Rectangle {
        required property var modelData
        x: modelData.place.x * area.width
        y: modelData.place.y * area.height
        width: modelData.place.w * area.width
        height: modelData.place.h * area.height
        color: "transparent"
        radius: Style.space(4)
        border.width: 1
        border.color: Commons.Color.popups.textMuted || "#AEB7D0"
        opacity: 0.35
      }
    }

    Repeater {
      model: root.shown

      Rectangle {
        id: tile
        required property var modelData
        readonly property bool isChosen: modelData.id === root.chosen
        readonly property real homeX: modelData.place.x * area.width
        readonly property real homeY: modelData.place.y * area.height

        x: homeX
        y: homeY
        z: mouse.drag.active ? 3 : modelData.pinned ? 2 : modelData.floating ? 1 : 0
        width: Math.max(Style.space(10), modelData.place.w * area.width - 2)
        height: Math.max(Style.space(10), modelData.place.h * area.height - 2)
        radius: Style.space(4)
        color: Commons.Color.popups.surface || "#1F2640"
        opacity: modelData.leaving ? 0.35 : modelData.floating ? 0.92 : 1
        border.width: isChosen ? 2 : 1
        border.color: isChosen ? (Commons.Color.accent || "#BCAFFF") : (Commons.Color.popups.border || "#2A3252")

        Column {
          anchors.left: parent.left
          anchors.right: parent.right
          anchors.verticalCenter: parent.verticalCenter
          anchors.margins: Style.space(4)
          visible: parent.height > Style.space(16)

          PlainText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: tile.modelData.name
            color: Commons.Color.popups.text
            font.family: Style.font.family
            font.pixelSize: Math.max(10, Style.font.body - 2)
            font.bold: tile.isChosen
          }

          PlainText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: text !== "" && tile.height > Style.space(36)
            text: tile.modelData.pinned ? root.strings.t("arrange.mark.pinned")
              : tile.modelData.fullscreen ? root.strings.t("arrange.mark.fullscreen")
              : tile.modelData.grouped ? root.strings.t("arrange.mark.grouped")
              : tile.modelData.floating ? root.strings.t("arrange.mark.floating") : ""
            color: Commons.Color.popups.textMuted || "#AEB7D0"
            font.family: Style.font.family
            font.pixelSize: Math.max(9, Style.font.body - 4)
          }
        }

        MouseArea {
          id: mouse
          anchors.fill: parent
          cursorShape: Qt.PointingHandCursor
          drag.target: root.canDrag && !root.drafting ? tile : null
          drag.threshold: Style.space(6)
          preventStealing: true
          onPressed: {
            root.held = true
            root.picked(tile.modelData.id)
          }
          onReleased: function(event) {
            if (drag.active) {
              var at = mapToItem(area, event.x, event.y)
              root.dropped(tile.modelData.id, tile.x / area.width, tile.y / area.height, at.x / area.width, at.y / area.height)
            }
            back()
          }
          onCanceled: back()

          // It stays where it is until the service says otherwise.
          function back() {
            tile.x = Qt.binding(function() { return tile.homeX })
            tile.y = Qt.binding(function() { return tile.homeY })
            root.held = false
          }
        }
      }
    }
  }
}
