import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Look.js" as Look

// A framed text: a warning, a file, a command.
Rectangle {
  id: root

  property string text: ""
  property bool warns: false
  // Code, a file or a command: a size smaller. The font is the one coding font
  // of the whole panel either way.
  property bool mono: false

  height: label.implicitHeight + Style.space(12)
  radius: 0
  color: warns ? Look.warningSurface(Commons.Color.popups, Commons.Color.warning) : Look.surface(Commons.Color.popups)
  border.width: 1
  border.color: warns ? Look.warning(Commons.Color.popups, Commons.Color.warning) : Look.line(Commons.Color.popups)

  MakeLabel {
    id: label
    anchors.left: parent.left
    anchors.right: parent.right
    anchors.verticalCenter: parent.verticalCenter
    anchors.margins: Style.space(6)
    text: root.text
    color: Commons.Color.popups.text
    font.family: Style.font.family
    font.pixelSize: root.mono ? Math.max(10, Style.font.body - 2) : Style.font.body
  }
}
