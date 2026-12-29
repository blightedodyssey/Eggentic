import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Look.js" as Look

// A small button of the Arrange view. The key that does the same is behind it.
Rectangle {
  id: root

  property string label: ""
  property string shortcut: ""
  property bool strong: false
  signal chosen()

  radius: Style.space(8)
  width: Math.min(row.implicitWidth + Style.space(16), parent ? parent.width : Infinity)
  height: Style.space(26)
  opacity: enabled ? 1.0 : 0.45
  color: strong && enabled ? Commons.Color.accent : mouse.containsMouse ? Look.surface(Commons.Color.popups) : "transparent"
  border.width: 1
  border.color: strong && enabled ? Commons.Color.accent : Look.line(Commons.Color.popups)

  Row {
    id: row
    anchors.centerIn: parent
    spacing: Style.space(6)

    PlainText {
      text: root.label
      color: root.strong && root.enabled ? Look.on(Commons.Color.accent, Commons.Color.popups) : Commons.Color.popups.text
      font.family: Style.font.family
      font.pixelSize: Style.font.body
      font.bold: root.strong
    }

    PlainText {
      visible: root.shortcut !== ""
      text: root.shortcut
      color: root.strong && root.enabled ? Look.on(Commons.Color.accent, Commons.Color.popups) : Look.quiet(Commons.Color.popups)
      font.family: Style.font.family
      font.pixelSize: Math.max(10, Style.font.body - 2)
      anchors.verticalCenter: parent.verticalCenter
    }
  }

  MouseArea {
    id: mouse
    anchors.fill: parent
    hoverEnabled: true
    cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
    onClicked: root.chosen()
  }
}
