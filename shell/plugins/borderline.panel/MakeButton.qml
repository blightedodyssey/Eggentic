import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

// A button that Tab reaches. "main" is the step that goes on.
Button {
  property bool main: false

  focusable: true
  bordered: true
  selected: main
  opacity: enabled ? 1.0 : 0.45
  foreground: Commons.Color.popups.text

  // Which one Enter presses. In many themes the kit's own mark for it is a
  // little grey, next to a main button that is filled anyway.
  Rectangle {
    anchors.fill: parent
    visible: parent.activeFocus
    color: "transparent"
    border.width: 2
    border.color: Commons.Color.popups.text
    radius: parent.radius
  }
}
