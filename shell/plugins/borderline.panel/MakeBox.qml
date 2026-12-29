import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Look.js" as Look

// A framed text: a warning, a file, a command.
Rectangle {
  id: root

  property string text: ""
  property bool warns: false
  property bool mono: false

  height: label.implicitHeight + Style.space(12)
  radius: Style.space(8)
  color: warns ? Look.orangeSurface(Commons.Color.popups) : Look.surface(Commons.Color.popups)
  border.width: 1
  border.color: warns ? Look.orange(Commons.Color.popups) : Look.line(Commons.Color.popups)

  MakeLabel {
    id: label
    anchors.left: parent.left
    anchors.right: parent.right
    anchors.verticalCenter: parent.verticalCenter
    anchors.margins: Style.space(6)
    text: root.text
    color: Commons.Color.popups.text
    font.family: root.mono ? "monospace" : Style.font.family
    font.pixelSize: root.mono ? Math.max(10, Style.font.body - 2) : Style.font.body
  }
}
