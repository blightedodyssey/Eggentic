import QtQuick
import qs.Commons
import qs.Commons as Commons
import "MakeModel.js" as Make
import "Look.js" as Look

// One field of a draft, with what is wrong with it.
Column {
  id: root

  required property var link
  required property var strings
  required property var field

  readonly property var value: Make.get(link.draft, field.id)
  readonly property string name: Make.lastPart(field.id)
  readonly property var findings: Make.findingsFor(link.tool, link.draft, field.id)

  function put(value) {
    root.link.edit(root.field.id, value)
  }

  spacing: Style.space(4)

  MakeLabel {
    width: parent.width
    quiet: true
    text: root.strings.t("make.field." + root.name)
  }

  Loader {
    width: parent.width
    sourceComponent: {
      switch (root.field.type) {
        case "choice": return choice
        case "toggle": return toggle
        case "picks": return picks
        case "rows": return rows
      }
      return input
    }
  }

  Component {
    id: input
    MakeInput {
      tall: root.field.type !== "line"
      epoch: root.link.epoch
      value: root.field.type === "lines" ? Make.toLines(root.value) : String(root.value || "")
      onEdited: function(text) { root.put(root.field.type === "lines" ? Make.fromLines(text) : text) }
    }
  }

  Component {
    id: choice
    Flow {
      spacing: Style.space(6)
      Repeater {
        model: root.field.options
        MakeButton {
          required property string modelData
          selected: root.value === modelData
          text: root.strings.t("make.option." + modelData, modelData)
          onClicked: root.put(modelData)
        }
      }
    }
  }

  Component {
    id: toggle
    Flow {
      spacing: Style.space(6)
      Repeater {
        model: [true, false]
        MakeButton {
          required property bool modelData
          selected: root.value === modelData
          text: root.strings.t(modelData ? "make.yes" : "make.no")
          onClicked: root.put(modelData)
        }
      }
    }
  }

  Component {
    id: picks
    Column {
      spacing: Style.space(6)
      Repeater {
        model: root.field.options
        Column {
          id: option
          required property var modelData
          readonly property bool chosen: (root.value || []).indexOf(modelData.name) >= 0
          width: parent.width
          spacing: Style.space(2)
          MakeButton {
            enabled: option.modelData.reads
            selected: option.chosen
            text: (option.chosen ? "\u2713 " : "") + option.modelData.name
            onClicked: root.put(Make.pick(root.value || [], root.field.options, option.modelData.name))
          }
          MakeLabel {
            width: parent.width
            visible: text !== ""
            quiet: true
            text: option.modelData.reads ? option.modelData.about : option.modelData.name + " " + root.strings.t("make.cannot_choose")
          }
        }
      }
    }
  }

  Component {
    id: rows
    MakeRows {
      link: root.link
      strings: root.strings
      fieldId: root.field.id
    }
  }

  Repeater {
    model: root.findings
    MakeLabel {
      required property var modelData
      width: root.width
      quiet: true
      color: modelData.stops ? Look.warningText(Commons.Color.popups, Commons.Color.warning) : Look.quiet(Commons.Color.popups)
      text: (modelData.stops ? "\u26A0 " : "") + modelData.text
    }
  }
}
