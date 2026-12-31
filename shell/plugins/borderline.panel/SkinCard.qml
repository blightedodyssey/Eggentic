import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model
import "Notices.js" as Notices
import "Skin.js" as Skin

// A notification while a skin is on. It says and does what NoticeCard does, in
// the skin's own frame and with the agent's creature. A card that needs the
// person is filled with the one colour that is used for nothing else.
// Everything is a still picture.
Item {
  id: root

  required property var item
  required property var strings
  required property var skin
  property string family: ""
  property bool chosen: false
  property bool reading: false
  property bool focusEnabled: false
  property bool queueStale: false

  signal picked()
  signal goRequested(string itemId)

  readonly property string kind: Notices.cardKind(root.item)
  readonly property bool asks: kind === "question" || kind === "yes"
  readonly property color ink: asks ? skin.colors.needs_text : skin.colors.text
  readonly property color quiet: asks ? skin.colors.needs_text : skin.colors.muted
  readonly property string line: Skin.lineOf(root.skin, root.item)
  readonly property int gap: Style.space(3)
  readonly property int corner: skin.card.corner

  implicitHeight: card.height + 2 * gap

  Rectangle {
    visible: root.chosen
    anchors.fill: parent
    radius: 0
    color: "transparent"
    border.width: 2
    border.color: Commons.Color.popups.text
  }

  // Only seen when the frame's picture is gone, so the words still read.
  Rectangle {
    visible: card.status !== BorderImage.Ready
    anchors.fill: card
    radius: 0
    color: root.asks ? root.skin.colors.needs : root.skin.colors.panel
    border.width: 2
    border.color: root.ink
  }

  BorderImage {
    id: card
    x: root.gap
    y: root.gap
    width: root.width - 2 * root.gap
    height: Math.max(body.implicitHeight, creature.height) + 2 * root.corner + Style.space(8)
    source: Skin.url(root.asks ? root.skin.card.needs_file : root.skin.card.file)
    border { left: root.corner; top: root.corner; right: root.corner; bottom: root.corner }
    horizontalTileMode: BorderImage.Round
    verticalTileMode: BorderImage.Round
    smooth: false

    Image {
      id: creature
      x: root.corner + Style.space(2)
      y: root.corner + Style.space(4)
      width: 48
      height: 48
      smooth: false
      source: Skin.pictureOf(root.skin, root.item.id, Skin.stateOf(root.item))
      opacity: root.item.observedState === "unknown" && !root.asks ? 0.45 : 1
    }

    Column {
      id: body
      anchors.left: creature.right
      anchors.right: parent.right
      anchors.leftMargin: Style.space(8)
      anchors.rightMargin: root.corner + Style.space(2)
      y: root.corner + Style.space(4)
      spacing: Style.space(4)

      HeadingText {
        width: parent.width
        skin: root.skin
        family: root.family
        text: root.item.project + " / " + root.item.agent
        color: root.ink
      }

      // The state in plain words first. What the creature says is only fun.
      PlainText {
        width: parent.width
        text: root.strings.t(Model.stateLabelKey(root.item)) + (root.line !== "" ? " \u00b7 " + root.line : "")
        color: root.quiet
        font.family: Style.font.family
        font.pixelSize: Math.max(10, Style.font.body - 2)
        font.bold: root.asks
      }

      PlainText {
        width: parent.width
        visible: root.item.summary !== ""
        wrapMode: Text.WordWrap
        maximumLineCount: root.reading ? 8 : 2
        text: root.item.summary
        color: root.kind === "working" ? root.quiet : root.ink
        font.family: Style.font.family
        font.pixelSize: Style.font.body
      }

      // Reading it says where the answer goes, which is never here.
      PlainText {
        visible: root.reading
        width: parent.width
        wrapMode: Text.WordWrap
        text: root.strings.t(Notices.readKey(root.item)) + " (" + root.item.source + ")"
        color: root.quiet
        font.family: Style.font.family
        font.pixelSize: Math.max(10, Style.font.body - 1)
      }

      Rectangle {
        readonly property bool enabledAction: Model.canFocusItem(root.item, root.queueStale, root.focusEnabled)
        visible: root.focusEnabled
        radius: 0
        height: Style.space(26)
        width: focusLbl.implicitWidth + Style.space(16)
        // Turned over on a card that needs the person, so it stands out there.
        color: enabledAction && root.asks ? root.ink : "transparent"
        border.width: 2
        border.color: root.ink
        opacity: enabledAction ? 1.0 : 0.6

        PlainText {
          id: focusLbl
          anchors.centerIn: parent
          text: root.strings.t("action.focus") + "  G"
          color: parent.enabledAction && root.asks ? root.skin.colors.needs : root.ink
          font.family: Style.font.family
          font.pixelSize: Math.max(10, Style.font.body - 1)
          font.bold: true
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
