import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Look.js" as Look

// The keys that work in the panel now, each in a square box beside what it
// does. Only those that do something are shown.
Flow {
  id: root

  required property var strings
  // From Notices.hints.
  property var hints: []

  spacing: Style.space(10)

  Repeater {
    model: root.hints

    Row {
      required property var modelData
      spacing: Style.space(4)

      Rectangle {
        radius: 0
        width: keyText.implicitWidth + Style.space(8)
        height: keyText.implicitHeight + Style.space(2)
        color: "transparent"
        border.width: 1
        border.color: Look.line(Commons.Color.popups)

        PlainText {
          id: keyText
          anchors.centerIn: parent
          text: modelData.keys
          color: Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Math.max(10, Style.font.body - 2)
          font.bold: true
        }
      }

      PlainText {
        anchors.verticalCenter: parent.verticalCenter
        text: root.strings.t(modelData.what)
        color: Look.quiet(Commons.Color.popups)
        font.family: Style.font.family
        font.pixelSize: Math.max(10, Style.font.body - 2)
      }
    }
  }
}
