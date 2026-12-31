import QtQuick

// Every plugin-owned text sink uses Text.PlainText so untrusted data can never
// be interpreted as HTML or trigger remote image loads.
Text {
  textFormat: Text.PlainText
  elide: Text.ElideRight
}
