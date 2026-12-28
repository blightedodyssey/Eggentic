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
}
