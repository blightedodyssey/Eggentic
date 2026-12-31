import QtQuick
import qs.Commons
import "Skin.js" as Skin

// A heading: in the skin's pixel font when a skin is on, else in the one font
// of the panel.
PlainText {
  property var skin: null
  property string family: ""

  font.family: family !== "" ? family : Style.font.family
  font.pixelSize: skin !== null && family !== "" ? Skin.headingSize(skin, Style.font.body) : Style.font.body
  font.bold: family === ""
}
