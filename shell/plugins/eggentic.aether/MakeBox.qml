import QtQuick
import qs.Commons
import qs.Commons as Commons

// A framed text: a warning, a file, a command.
Rectangle {
  id: root

  property string text: ""
  property bool warns: false
  property bool mono: false

  height: label.implicitHeight + Style.space(12)
  radius: Style.space(8)
  color: warns ? "#33261E" : (Commons.Color.popups.surface || "#1F2640")
  border.width: 1
  border.color: warns ? "#F4B886" : (Commons.Color.popups.border || "#2A3252")

  MakeLabel {
    id: label
    anchors.left: parent.left
    anchors.right: parent.right
    anchors.verticalCenter: parent.verticalCenter
    anchors.margins: Style.space(6)
    text: root.text
    color: root.warns ? "#F5F5FF" : Commons.Color.popups.text
    font.family: root.mono ? "JetBrains Mono" : Style.font.family
    font.pixelSize: root.mono ? Math.max(10, Style.font.body - 2) : Style.font.body
  }
}
