import QtQuick
import "Modes.js" as Modes

// A creature drawn in square cells of whole pixels, once: nothing in it moves
// and it asks for no frame while nothing about it changes.
Item {
  id: root

  property var rows: []
  property int cell: 4
  property color color: "transparent"
  property color secondColor: color

  implicitWidth: (root.rows.length > 0 ? root.rows[0].length : 0) * root.cell
  implicitHeight: root.rows.length * root.cell

  Repeater {
    model: Modes.cells(root.rows)

    Rectangle {
      required property var modelData
      x: modelData.x * root.cell
      y: modelData.y * root.cell
      width: root.cell
      height: root.cell
      radius: 0
      antialiasing: false
      color: modelData.second ? root.secondColor : root.color
    }
  }
}
