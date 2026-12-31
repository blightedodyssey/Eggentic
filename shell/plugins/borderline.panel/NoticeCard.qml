import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model
import "Notices.js" as Notices
import "Look.js" as Look

// One notification. Each kind reads differently at a glance: a plain question
// has a solid bar in the theme's accent down its side and its state in a filled
// tag; a card at work stays quiet, with a still hourglass; one that asks for a
// yes keeps the warning colour of permissions. The chosen card has a frame of its own
// outside the card, so it never hides which kind it is. Nothing here moves by
// itself, and nothing answers the agent.
Item {
  id: root

  required property var item
  required property var strings
  property bool chosen: false
  property bool reading: false
  property bool focusEnabled: false
  property bool queueStale: false

  signal picked()
  signal goRequested(string itemId)

  readonly property string kind: Notices.cardKind(root.item)
  readonly property bool asks: kind === "question" || kind === "yes"
  readonly property color kindColor: kind === "yes" ? Look.warning(Commons.Color.popups, Commons.Color.warning)
    : kind === "question" ? Commons.Color.accent : Look.line(Commons.Color.popups)
  readonly property int gap: Style.space(3)

  implicitHeight: card.height + 2 * gap

  // The choice: a frame in the text's colour, a little outside the card.
  Rectangle {
    visible: root.chosen
    anchors.fill: parent
    radius: 0
    color: "transparent"
    border.width: 2
    border.color: Commons.Color.popups.text
  }

  Rectangle {
    id: card
    x: root.gap
    y: root.gap
    width: root.width - 2 * root.gap
    height: body.implicitHeight + Style.space(16)
    radius: 0
    color: root.kind === "working" || root.kind === "done" || root.kind === "rest"
      ? Commons.Color.popups.background : Look.surface(Commons.Color.popups)
    border.width: root.kind === "yes" ? 2 : 1
    border.color: root.kindColor

    // A plain question's bar down the side.
    Rectangle {
      visible: root.kind === "question"
      x: 0
      y: 0
      width: Style.space(5)
      height: parent.height
      radius: 0
      color: Commons.Color.accent
    }

    PixelIcon {
      id: icon
      name: Notices.iconOf(root.item)
      room: Style.font.body
      x: Style.space(14)
      y: Style.space(10)
      color: root.kind === "yes" ? Look.warningText(Commons.Color.popups, Commons.Color.warning)
        : root.kind === "question" ? Commons.Color.accent : Look.quiet(Commons.Color.popups)
      secondColor: root.kind === "working" ? Commons.Color.accent : color
    }

    Column {
      id: body
      anchors.left: icon.right
      anchors.right: parent.right
      anchors.top: parent.top
      anchors.leftMargin: Style.space(8)
      anchors.rightMargin: Style.space(8)
      anchors.topMargin: Style.space(8)
      spacing: Style.space(4)

      Row {
        width: parent.width
        spacing: Style.space(8)

        // Filled for what needs the person, plain words for the rest.
        Rectangle {
          visible: root.asks
          radius: 0
          width: tagText.implicitWidth + Style.space(10)
          height: tagText.implicitHeight + Style.space(2)
          color: root.kind === "yes" ? Look.warningSurface(Commons.Color.popups, Commons.Color.warning) : Commons.Color.accent
          border.width: root.kind === "yes" ? 1 : 0
          border.color: Look.warning(Commons.Color.popups, Commons.Color.warning)

          PlainText {
            id: tagText
            anchors.centerIn: parent
            text: root.strings.t(Model.stateLabelKey(root.item))
            color: root.kind === "yes" ? Look.warningText(Commons.Color.popups, Commons.Color.warning)
              : Look.on(Commons.Color.accent, Commons.Color.popups)
            font.family: Style.font.family
            font.pixelSize: Math.max(10, Style.font.body - 2)
            font.bold: true
          }
        }

        PlainText {
          visible: !root.asks
          text: root.strings.t(Model.stateLabelKey(root.item))
          color: Look.quiet(Commons.Color.popups)
          font.family: Style.font.family
          font.pixelSize: Math.max(10, Style.font.body - 2)
        }

        PlainText {
          text: "\u00b7 " + root.item.source
          color: Look.quiet(Commons.Color.popups)
          font.family: Style.font.family
          font.pixelSize: Math.max(10, Style.font.body - 2)
        }
      }

      PlainText {
        width: parent.width
        elide: Text.ElideRight
        text: root.item.project + " / " + root.item.agent
        color: Commons.Color.popups.text
        font.family: Style.font.family
        font.pixelSize: Style.font.body
        font.bold: true
      }

      PlainText {
        width: parent.width
        visible: root.item.summary !== ""
        wrapMode: Text.WordWrap
        maximumLineCount: root.reading ? 8 : 2
        elide: Text.ElideRight
        text: root.item.summary
        color: root.kind === "working" ? Look.quiet(Commons.Color.popups) : Commons.Color.popups.text
        font.family: Style.font.family
        font.pixelSize: Style.font.body
      }

      // Reading it says where the answer goes, which is never here.
      PlainText {
        visible: root.reading
        width: parent.width
        wrapMode: Text.WordWrap
        text: root.strings.t(Notices.readKey(root.item))
        color: root.kind === "yes" ? Look.warningText(Commons.Color.popups, Commons.Color.warning) : Look.quiet(Commons.Color.popups)
        font.family: Style.font.family
        font.pixelSize: Math.max(10, Style.font.body - 1)
      }

      Rectangle {
        readonly property bool enabledAction: Model.canFocusItem(root.item, root.queueStale, root.focusEnabled)
        visible: root.focusEnabled
        radius: 0
        height: Style.space(26)
        width: focusLbl.implicitWidth + Style.space(16)
        color: enabledAction ? Commons.Color.accent : "transparent"
        border.width: 1
        border.color: enabledAction ? Commons.Color.accent : Look.line(Commons.Color.popups)
        opacity: enabledAction ? 1.0 : 0.72

        PlainText {
          id: focusLbl
          anchors.centerIn: parent
          text: root.strings.t("action.focus") + "  G"
          color: parent.enabledAction ? Look.on(Commons.Color.accent, Commons.Color.popups) : Look.quiet(Commons.Color.popups)
          font.family: Style.font.family
          font.pixelSize: Math.max(10, Style.font.body - 1)
          font.bold: parent.enabledAction
        }

        MouseArea {
          anchors.fill: parent
          enabled: parent.enabledAction
          cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
          onClicked: root.goRequested(root.item.id)
        }
      }
    }

    // A click still chooses a card, but nothing needs one.
    MouseArea {
      anchors.fill: parent
      z: -1
      onClicked: root.picked()
    }
  }
}
