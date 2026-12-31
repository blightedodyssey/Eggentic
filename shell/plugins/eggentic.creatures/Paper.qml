import QtQuick
import qs.Commons
import "Skin.js" as Skin

// A small piece of paper with a few words, in the skin's colours and font.
Rectangle {
  required property var skin
  property string family: ""
  property alias text: words.text
  readonly property int fullWidth: Math.ceil(words.implicitWidth) + 12

  implicitHeight: words.implicitHeight + 6
  color: skin.colors.panel
  border { width: 2; color: skin.colors.edge }
  radius: 0
  antialiasing: false

  PlainText {
    id: words
    anchors.centerIn: parent
    elide: Text.ElideNone
    color: parent.skin.colors.text
    font.family: parent.family !== "" ? parent.family : Style.font.family
    font.pixelSize: Skin.headingSize(parent.skin, parent.skin.font.size)
  }
}
