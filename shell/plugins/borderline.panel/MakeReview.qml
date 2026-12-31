import QtQuick
import qs.Commons
import qs.Commons as Commons
import "MakeModel.js" as Make
import "Look.js" as Look

// Everything that a yes would do, and the only button that says it.
Column {
  id: root

  required property var link
  required property var strings

  readonly property var review: link.review
  readonly property string action: review ? review.action : "publish"

  spacing: Style.space(12)

  MakeLabel {
    width: parent.width
    strong: true
    text: {
      if (!root.review) return ""
      if (!root.review.ready) return root.strings.t("make.review.not_ready")
      const title = root.strings.t("make.review." + root.action)
      return title.includes("%1") ? title.arg(root.review.to) : title
    }
  }

  MakeLabel {
    width: parent.width
    quiet: true
    text: root.review ? root.review.key : ""
  }

  Repeater {
    model: root.review ? root.review.findings || [] : []
    MakeLabel {
      required property var modelData
      width: root.width
      color: modelData.stops ? Look.warningText(Commons.Color.popups, Commons.Color.warning) : Commons.Color.popups.text
      text: (modelData.stops ? "\u26A0 " : "") + modelData.text
    }
  }

  Repeater {
    model: root.review ? root.review.facts || [] : []
    Column {
      id: fact
      required property var modelData
      width: root.width
      spacing: Style.space(2)
      MakeLabel {
        quiet: true
        text: root.strings.t("make.fact." + fact.modelData.label)
      }
      MakeLabel {
        width: parent.width
        text: fact.modelData.text
      }
    }
  }

  Column {
    visible: root.review !== null && (root.review.preview || "") !== ""
    width: parent.width
    spacing: Style.space(4)
    MakeLabel {
      quiet: true
      text: root.strings.t(root.review && root.review.key.startsWith("mcp/") ? "make.section.told"
        : root.review && root.review.key.startsWith("api/") ? "make.section.told_and_sent" : "make.section.preview")
    }
    MakeBox {
      width: parent.width
      mono: true
      text: root.review ? root.review.preview || "" : ""
    }
  }

  Repeater {
    model: root.review ? root.review.changes || [] : []
    Column {
      id: change
      required property var modelData
      width: root.width
      spacing: Style.space(4)
      MakeLabel {
        width: parent.width
        quiet: true
        wrapMode: Text.WrapAnywhere
        text: root.strings.t("make.section.changes") + ": " + change.modelData.path
      }
      MakeBox {
        width: parent.width
        mono: true
        text: Make.diffText(change.modelData.before, change.modelData.after)
      }
    }
  }

  Column {
    visible: root.review !== null && (root.review.cases || []).length > 0
    width: parent.width
    spacing: Style.space(4)
    MakeLabel {
      quiet: true
      text: root.strings.t("make.section.cases")
    }
    Repeater {
      model: root.review ? root.review.cases || [] : []
      MakeLabel {
        required property var modelData
        width: root.width
        quiet: true
        color: modelData.pass ? Look.quiet(Commons.Color.popups) : Look.warningText(Commons.Color.popups, Commons.Color.warning)
        text: modelData.pass ? "\u2713 " + modelData.name + ": " + modelData.got
          : "\u26A0 " + root.strings.t("make.case.failed").arg(modelData.name).arg(modelData.want).arg(modelData.got)
      }
    }
  }

  Row {
    spacing: Style.space(8)
    MakeButton {
      enabled: !root.link.busy
      text: root.strings.t("make.cancel")
      onClicked: root.link.cancelReview()
    }
    MakeButton {
      visible: root.review !== null && root.review.ready === true
      enabled: visible && !root.link.busy
      main: true
      text: root.strings.t("make.yes." + root.action)
      onClicked: root.link.approve()
    }
  }
}
