import QtQuick
import "Pixels.js" as Pixels

// One pixel icon from Pixels.js. Square cells of whole pixels, drawn once: it
// never moves and asks for no frame while nothing about it changes.
Item {
  id: root

  property string name: ""
  // The height it may take. Cells are whole pixels, so it can come out smaller.
  property real room: 8
  property color color: "transparent"
  property color secondColor: color

  readonly property int cell: Pixels.cellSize(root.name, root.room)

  implicitWidth: Pixels.width(root.name) * cell
  implicitHeight: Pixels.height(root.name) * cell

  Repeater {
    model: Pixels.cells(root.name)

    Rectangle {
      required property var modelData
      x: modelData.x * root.cell
      y: modelData.y * root.cell
      width: root.cell
      height: root.cell
      color: modelData.second ? root.secondColor : root.color
      antialiasing: false
    }
  }
}
