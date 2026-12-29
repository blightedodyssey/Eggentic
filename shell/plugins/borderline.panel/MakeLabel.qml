import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Look.js" as Look

// A line of plain text in the look of the panel. "quiet" is for what explains
// something else.
PlainText {
  property bool quiet: false
  property bool strong: false

  wrapMode: Text.Wrap
  elide: Text.ElideNone
  color: quiet ? Look.quiet(Commons.Color.popups) : Commons.Color.popups.text
  font.family: Style.font.family
  font.pixelSize: quiet ? Math.max(10, Style.font.body - 2) : Style.font.body
  font.bold: strong
}
