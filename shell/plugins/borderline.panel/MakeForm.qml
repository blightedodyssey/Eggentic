import QtQuick
import qs.Commons
import "MakeModel.js" as Make

// One draft: its fields, what is wrong with them, and what can be done.
Column {
  id: root

  required property var link
  required property var strings

  readonly property var draft: link.draft
  readonly property var tool: link.tool
  readonly property string kind: draft ? draft.kind : ""
  readonly property var fields: Make.fields(kind, link.offer)
  readonly property bool canLook: kind === "mcp"
  readonly property bool lookFirst: canLook && link.offer.length === 0

  spacing: Style.space(12)

  Row {
    spacing: Style.space(8)
    MakeButton {
      enabled: !root.link.busy
      text: root.strings.t("make.back")
      onClicked: root.link.leave()
    }
    MakeLabel {
      anchors.verticalCenter: parent.verticalCenter
      strong: true
      text: root.kind !== "" ? root.strings.t("make.kind." + root.kind) : ""
    }
  }

  MakeBox {
    visible: root.link.leaving
    width: parent.width
    warns: true
    text: root.strings.t("make.leave")
  }

  Column {
    visible: root.link.conflict !== null
    width: parent.width
    spacing: Style.space(6)
    MakeBox {
      width: parent.width
      warns: true
      text: root.strings.t("make.conflict") + (root.link.conflict
        ? "\n" + Make.onlyChanged(JSON.stringify(Make.toSend(root.draft), null, 1), JSON.stringify(Make.filled(root.link.conflict.draft), null, 1)) : "")
    }
    Row {
      spacing: Style.space(8)
      MakeButton {
        text: root.strings.t("make.conflict_theirs")
        onClicked: root.link.takeTheirs()
      }
      MakeButton {
        text: root.strings.t("make.conflict_mine")
        onClicked: root.link.keepMine()
      }
    }
  }

  Column {
    id: importer
    property bool open: false
    visible: root.kind === "api"
    width: parent.width
    spacing: Style.space(6)

    MakeButton {
      visible: !importer.open
      text: root.strings.t("make.import")
      onClicked: importer.open = true
    }
    MakeLabel {
      visible: importer.open
      quiet: true
      text: root.strings.t("make.import_file")
    }
    MakeInput {
      id: file
      property string path: ""
      visible: importer.open
      enabled: visible
      width: parent.width
      onEdited: function(text) { path = text.trim() }
    }
    MakeButton {
      visible: importer.open
      enabled: !root.link.busy && file.path !== ""
      text: root.strings.t("make.import_read")
      onClicked: root.link.readOperations(file.path)
    }
    Repeater {
      model: root.link.operations
      MakeButton {
        required property var modelData
        text: modelData.id + (modelData.about !== "" ? " · " + modelData.about : "")
        onClicked: {
          importer.open = false
          root.link.importOperation(modelData)
        }
      }
    }
  }

  Repeater {
    model: root.fields
    MakeField {
      required property var modelData
      field: modelData
      link: root.link
      strings: root.strings
      width: root.width
      visible: Make.isShown(root.draft, modelData)
      enabled: visible
    }
  }

  Repeater {
    model: Make.otherFindings(root.tool ? root.tool.findings : [], root.fields)
    MakeLabel {
      required property var modelData
      width: root.width
      quiet: true
      text: modelData.text
    }
  }

  Flow {
    width: parent.width
    spacing: Style.space(8)
    MakeButton {
      visible: root.canLook
      main: root.lookFirst
      enabled: visible && !root.link.busy
      text: root.strings.t("make.look")
      onClicked: root.link.save(function() { root.link.openReview("look", root.tool.key, 0) })
    }
    MakeButton {
      visible: !root.lookFirst
      main: true
      enabled: visible && !root.link.busy
      text: root.strings.t("make.test")
      onClicked: root.link.save(function() { root.link.openReview("publish", root.tool.key, 0) })
    }
    MakeButton {
      enabled: !root.link.busy
      text: root.strings.t("make.save")
      onClicked: root.link.save(null)
    }
    MakeButton {
      visible: root.tool !== null && root.tool.rev > 0
      enabled: visible && !root.link.busy
      text: root.strings.t("make.drop")
      onClicked: root.link.dropDraft()
    }
    MakeButton {
      visible: root.tool !== null && root.tool.now > 0
      enabled: visible && !root.link.busy
      text: root.strings.t("make.take_back")
      onClicked: root.link.openReview("off", root.tool.key, 0)
    }
  }

  Column {
    visible: root.tool !== null && (root.tool.versions || []).length > 0
    width: parent.width
    spacing: Style.space(6)
    MakeLabel {
      quiet: true
      text: root.strings.t("make.versions")
    }
    Repeater {
      model: root.tool ? (root.tool.versions || []).slice().reverse() : []
      Row {
        id: version
        required property var modelData
        readonly property bool used: root.tool !== null && root.tool.now === modelData.n
        spacing: Style.space(8)
        MakeLabel {
          anchors.verticalCenter: parent.verticalCenter
          text: root.strings.t(version.used ? "make.version_now" : "make.version").arg(version.modelData.n)
            .arg(new Date(version.modelData.approved).toLocaleString(Qt.locale(), Locale.ShortFormat))
        }
        MakeButton {
          visible: !version.used
          enabled: visible && !root.link.busy
          text: root.strings.t("make.use_version")
          onClicked: root.link.openReview("back", root.tool.key, version.modelData.n)
        }
      }
    }
  }

  Column {
    // A skill gets to its agents by itself.
    visible: root.kind !== "skill" && root.tool !== null && (root.tool.brief || "") !== ""
    width: parent.width
    spacing: Style.space(6)
    MakeLabel {
      quiet: true
      text: root.strings.t(root.kind === "cli" ? "make.brief_start" : "make.brief")
    }
    MakeBox {
      width: parent.width
      mono: true
      text: root.tool ? root.tool.brief || "" : ""
    }
    MakeButton {
      text: root.strings.t("make.copy")
      onClicked: root.link.copy(root.tool.brief)
    }
  }
}
