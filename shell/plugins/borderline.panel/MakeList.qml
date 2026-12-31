import QtQuick
import qs.Commons
import qs.Commons as Commons
import "MakeModel.js" as Make
import "Look.js" as Look

// What there is, and what can be made.
Column {
  id: root

  required property var link
  required property var strings

  spacing: Style.space(12)

  MakeLabel {
    text: root.strings.t("make.new")
    quiet: true
  }

  Flow {
    width: parent.width
    spacing: Style.space(6)
    Repeater {
      model: Make.KINDS
      MakeButton {
        required property string modelData
        text: root.strings.t("make.kind." + modelData)
        onClicked: root.link.newDraft(modelData)
      }
    }
  }

  MakeLabel {
    visible: root.link.items.length === 0 && root.link.phase === "ready"
    width: parent.width
    quiet: true
    text: root.strings.t("make.empty")
  }

  Repeater {
    model: root.link.items

    Column {
      id: item
      required property var modelData
      width: root.width
      spacing: Style.space(2)

      Row {
        spacing: Style.space(8)
        MakeButton {
          enabled: !root.link.busy
          text: item.modelData.name
          onClicked: root.link.openTool(item.modelData.key)
        }
        MakeButton {
          visible: item.modelData.kind === "view" && item.modelData.now > 0
          enabled: visible && !root.link.busy
          text: root.strings.t("make.open_view")
          onClicked: root.link.openView(item.modelData.name)
        }
        MakeLabel {
          anchors.verticalCenter: parent.verticalCenter
          quiet: true
          text: root.strings.t("make.kind." + item.modelData.kind) + " · " + root.strings.t(Make.itemState(item.modelData))
        }
      }

      MakeLabel {
        width: parent.width
        visible: text !== ""
        quiet: true
        text: item.modelData.about
      }

      MakeLabel {
        width: parent.width
        visible: text !== ""
        quiet: true
        color: Look.warningText(Commons.Color.popups, Commons.Color.warning)
        text: item.modelData.changed
      }
    }
  }
}
