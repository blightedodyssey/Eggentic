import QtQuick
import qs.Commons
import qs.Commons as Commons
import "MakeModel.js" as Make
import "Look.js" as Look

// A list of small forms: the inputs of an action, or the rows of a view.
Column {
  id: root

  required property var link
  required property var strings
  required property string fieldId

  readonly property var rows: Make.get(link.draft, fieldId) || []
  // As text, so that it only changes when the columns do.
  readonly property string columnsText: link.draft ? JSON.stringify(Make.columns(link.draft, fieldId)) : "[]"
  readonly property var columns: JSON.parse(columnsText)
  // Counts up when a row goes, because the ones after it move.
  property int moved: 0

  function put(index, name, value) {
    var next = root.rows.map(function(row, i) {
      if (i !== index) return row
      var changed = Object.assign({}, row)
      changed[name] = value
      return changed
    })
    root.link.edit(root.fieldId, next)
  }

  spacing: Style.space(8)

  Repeater {
    model: root.rows.length

    Rectangle {
      id: card
      required property int index
      readonly property var row: root.rows[index] || {}
      width: root.width
      height: cells.implicitHeight + Style.space(16)
      radius: Style.space(8)
      color: "transparent"
      border.width: 1
      border.color: Look.line(Commons.Color.popups)

      Column {
        id: cells
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: Style.space(8)
        spacing: Style.space(6)

        Repeater {
          model: root.columns

          Row {
            id: cell
            required property var modelData
            readonly property var value: card.row[modelData.id]
            width: cells.width
            spacing: Style.space(8)

            MakeLabel {
              width: Style.space(110)
              anchors.verticalCenter: parent.verticalCenter
              quiet: true
              text: cell.modelData.label || root.strings.t("make.field." + cell.modelData.id)
            }

            MakeInput {
              visible: cell.modelData.type === "line"
              enabled: visible
              width: parent.width - Style.space(118)
              epoch: root.link.epoch + root.moved
              value: String(cell.value || "")
              onEdited: function(text) { root.put(card.index, cell.modelData.id, text) }
            }

            MakeButton {
              visible: cell.modelData.type !== "line"
              text: cell.modelData.type === "toggle"
                ? root.strings.t(cell.value === true ? "make.yes" : "make.no")
                : root.strings.t("make.option." + cell.value, String(cell.value || ""))
              onClicked: root.put(card.index, cell.modelData.id, cell.modelData.type === "toggle"
                ? cell.value !== true : Make.nextOf(cell.modelData.options, cell.value))
            }
          }
        }

        MakeButton {
          text: root.strings.t("make.remove_row")
          onClicked: {
            var at = card.index
            root.link.edit(root.fieldId, root.rows.filter(function(row, i) { return i !== at }))
            root.moved++
          }
        }
      }
    }
  }

  MakeButton {
    text: root.strings.t("make.add_row")
    onClicked: root.link.edit(root.fieldId, root.rows.concat([Make.emptyRow(root.fieldId)]))
  }
}
