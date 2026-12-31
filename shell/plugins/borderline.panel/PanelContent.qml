import QtQuick
import Quickshell
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model
import "Look.js" as Look

// Single Border-line pilot panel surface: three verbs (Do / Make / Arrange) and an
// explicit, non-approval-assuming review queue.
Column {
  id: root

  required property var strings
  property string activeVerb: "do"
  property bool queueStale: false
  property bool focusEnabled: false
  // Why the last click led nowhere, as a string key; "" for nothing to say.
  property string notice: ""
  property bool hasPriorWindow: false
  property string serviceState: "loading"
  // Already sanitized by Model.parseIpcFrame. Doing it again would drop the
  // trusted-approval mark.
  property var items: []
  // Talks to Make's program, see MakeLink.qml.
  property var makeLink: null

  signal verbChosen(string verb)
  signal focusRequested(string itemId)
  signal backRequested()
  signal refreshRequested()
  signal closeRequested()
  signal keyboardNeeded()

  readonly property bool canGoBack: focusEnabled && hasPriorWindow
  readonly property string currentVerb: Model.normalizeVerb(activeVerb)
  readonly property string bannerKey: Model.bannerKey(serviceState, queueStale, items.length)
  readonly property string emptyKey: Model.emptyKey(serviceState, queueStale)

  focus: true
  // The panel gives its keyboard here each time it opens. With a form of Make on
  // show it goes on to the first field, or a "1" would lead away from the form.
  onActiveFocusChanged: Qt.callLater(root.passOn)

  function passOn() {
    if (root.activeFocus) root.beginMake()
  }

  function beginMake() {
    if (make.item !== null) make.item.begin()
  }

  Keys.onPressed: function(event) {
    if (arrange.item !== null && arrange.item.key(event)) {
      event.accepted = true
    } else if (event.key === Qt.Key_1) {
      root.verbChosen("do")
      event.accepted = true
    } else if (event.key === Qt.Key_2) {
      root.verbChosen("make")
      event.accepted = true
    } else if (event.key === Qt.Key_3) {
      root.verbChosen("arrange")
      event.accepted = true
    } else if (event.key === Qt.Key_R) {
      if (arrange.item !== null) arrange.item.refresh()
      root.refreshRequested()
      event.accepted = true
    } else if (event.key === Qt.Key_B && root.canGoBack) {
      root.backRequested()
      event.accepted = true
    }
  }

  spacing: Style.space(12)

  // Header row: Border-line title + pilot scope badge.
  Row {
    width: parent.width
    spacing: Style.space(8)

    PlainText {
      text: root.strings.t("panel.title")
      color: Commons.Color.popups.text
      font.family: Style.font.family
      font.pixelSize: Style.font.subtitle
      font.bold: true
    }

    // About the cards. The other two tabs do change things, after a yes.
    Rectangle {
      visible: root.currentVerb === "do"
      anchors.verticalCenter: parent.verticalCenter
      radius: 0
      color: Look.surface(Commons.Color.popups)
      width: badgeText.implicitWidth + Style.space(12)
      height: badgeText.implicitHeight + Style.space(4)

      PlainText {
        id: badgeText
        anchors.centerIn: parent
        text: root.focusEnabled
          ? root.strings.t("panel.scope_badge")
          : root.strings.t("panel.informational_badge")
        color: Look.quiet(Commons.Color.popups)
        font.family: Style.font.family
        font.pixelSize: Math.max(10, Style.font.body - 2)
      }
    }
  }

  // Three-verb selector: Do / Make / Arrange.
  Row {
    width: parent.width
    spacing: Style.space(8)

    Repeater {
      model: Model.VERBS

      Rectangle {
        required property string modelData
        readonly property bool selected: root.currentVerb === modelData

        radius: 0
        height: Style.space(28)
        width: verbIcon.implicitWidth + Style.space(6) + verbLabel.implicitWidth + Style.space(20)
        color: selected ? Commons.Color.accent : "transparent"
        border.width: 1
        border.color: selected ? Commons.Color.accent : Look.line(Commons.Color.popups)

        Behavior on opacity {
          NumberAnimation {
            duration: Style.duration(120)
            easing.type: Easing.OutCubic
          }
        }

        PixelIcon {
          id: verbIcon
          name: modelData
          room: Style.font.body
          anchors.left: parent.left
          anchors.leftMargin: Style.space(10)
          anchors.verticalCenter: parent.verticalCenter
          color: verbLabel.color
          secondColor: selected ? verbLabel.color : Commons.Color.accent
        }

        PlainText {
          id: verbLabel
          anchors.left: verbIcon.right
          anchors.leftMargin: Style.space(6)
          anchors.verticalCenter: parent.verticalCenter
          text: root.strings.t("verb." + modelData)
          color: selected ? Look.on(Commons.Color.accent, Commons.Color.popups) : Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Style.font.body
          font.bold: selected
        }

        MouseArea {
          anchors.fill: parent
          cursorShape: Qt.PointingHandCursor
          onClicked: root.verbChosen(modelData)
        }
      }
    }
  }

  // Warning banner shown while the service can't be read or the queue is stale.
  Rectangle {
    visible: root.bannerKey !== ""
    width: parent.width
    height: visible ? bannerLabel.implicitHeight + Style.space(12) : 0
    radius: 0
    color: Look.warningSurface(Commons.Color.popups, Commons.Color.warning)
    border.width: 1
    border.color: Look.warning(Commons.Color.popups, Commons.Color.warning)

    PixelIcon {
      id: bannerIcon
      name: "warn"
      room: Style.font.body
      anchors.left: parent.left
      anchors.top: parent.top
      anchors.margins: Style.space(8)
      color: Look.warningText(Commons.Color.popups, Commons.Color.warning)
    }

    PlainText {
      id: bannerLabel
      anchors.left: bannerIcon.right
      anchors.right: parent.right
      anchors.verticalCenter: parent.verticalCenter
      anchors.margins: Style.space(6)
      wrapMode: Text.WordWrap
      text: root.bannerKey !== "" ? root.strings.t(root.bannerKey) : ""
      color: Commons.Color.popups.text
      font.family: Style.font.family
      font.pixelSize: Style.font.body
    }
  }

  PlainText {
    visible: root.notice !== ""
    width: parent.width
    wrapMode: Text.WordWrap
    text: root.notice !== "" ? root.strings.t(root.notice) : ""
    color: Commons.Color.popups.text
    font.family: Style.font.family
    font.pixelSize: Style.font.body
  }

  // Verb content: Do (review queue), Make (deferred), Arrange (ArrangePane.qml).
  Column {
    visible: root.currentVerb === "do"
    width: parent.width
    spacing: Style.space(8)

    PlainText {
      visible: root.items.length === 0 && root.emptyKey !== ""
      width: parent.width
      text: root.emptyKey !== "" ? root.strings.t(root.emptyKey) : ""
      color: Look.quiet(Commons.Color.popups)
      font.family: Style.font.family
      font.pixelSize: Style.font.body
    }

    Repeater {
      // A card stays the same one while its agent changes. Otherwise a change
      // between press and release would lose the click.
      model: ScriptModel {
        values: root.items
        objectProp: "key"
      }

      Rectangle {
        required property var modelData
        width: parent.width
        height: cardCol.implicitHeight + Style.space(16)
        radius: 0
        color: Look.surface(Commons.Color.popups)
        border.width: modelData.isApproval ? 2 : 1
        border.color: modelData.isApproval
          ? Look.warning(Commons.Color.popups, Commons.Color.warning)
          : Look.line(Commons.Color.popups)

        Column {
          id: cardCol
          anchors.left: parent.left
          anchors.right: parent.right
          anchors.top: parent.top
          anchors.margins: Style.space(8)
          spacing: Style.space(4)

          PlainText {
            width: parent.width
            text: modelData.project + " / " + modelData.agent
            color: Commons.Color.popups.text
            font.family: Style.font.family
            font.pixelSize: Style.font.body
            font.bold: true
          }

          PlainText {
            width: parent.width
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            text: root.strings.t(Model.stateLabelKey(modelData)) + " · " + modelData.source
            color: Look.quiet(Commons.Color.popups)
            font.family: Style.font.family
            font.pixelSize: Math.max(10, Style.font.body - 2)
          }

          PlainText {
            width: parent.width
            visible: modelData.summary !== ""
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            text: modelData.summary
            color: Commons.Color.popups.text
            font.family: Style.font.family
            font.pixelSize: Style.font.body
          }

          Row {
            visible: root.focusEnabled
            spacing: Style.space(8)

            Rectangle {
              readonly property bool enabledAction: Model.canFocusItem(modelData, root.queueStale, root.focusEnabled)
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
                text: root.strings.t("action.focus")
                color: parent.enabledAction ? Look.on(Commons.Color.accent, Commons.Color.popups) : Look.quiet(Commons.Color.popups)
                font.family: Style.font.family
                font.pixelSize: Math.max(10, Style.font.body - 1)
                font.bold: parent.enabledAction
              }

              MouseArea {
                anchors.fill: parent
                enabled: parent.enabledAction
                cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
                onClicked: root.focusRequested(modelData.id)
              }
            }
          }
        }
      }
    }

    // Footer actions: Back (independent prior window) and Refresh (read-only).
    Row {
      spacing: Style.space(8)

      Rectangle {
        visible: root.focusEnabled
        radius: 0
        height: Style.space(26)
        width: backLbl.implicitWidth + Style.space(16)
        opacity: root.canGoBack ? 1.0 : 0.45
        color: "transparent"
        border.width: 1
        border.color: Look.line(Commons.Color.popups)

        PlainText {
          id: backLbl
          anchors.centerIn: parent
          text: root.strings.t("action.back")
          color: Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Style.font.body
        }

        MouseArea {
          anchors.fill: parent
          enabled: root.canGoBack
          cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
          onClicked: root.backRequested()
        }
      }

      Rectangle {
        radius: 0
        height: Style.space(26)
        width: refreshLbl.implicitWidth + Style.space(16)
        color: "transparent"
        border.width: 1
        border.color: Look.line(Commons.Color.popups)

        PlainText {
          id: refreshLbl
          anchors.centerIn: parent
          text: root.strings.t("action.refresh")
          color: Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Style.font.body
        }

        MouseArea {
          anchors.fill: parent
          cursorShape: Qt.PointingHandCursor
          onClicked: root.refreshRequested()
        }
      }
    }
  }

  Loader {
    id: make
    active: root.currentVerb === "make" && root.makeLink !== null
    visible: active
    width: parent.width
    onLoaded: Qt.callLater(root.beginMake) // Chosen while the panel is open.
    sourceComponent: Component {
      MakeContent {
        link: root.makeLink
        onCloseRequested: root.closeRequested()
      }
    }
  }

  PlainText {
    visible: root.currentVerb === "make" && root.makeLink === null
    width: parent.width
    wrapMode: Text.WordWrap
    text: root.strings.t("make.placeholder")
    color: Look.quiet(Commons.Color.popups)
    font.family: Style.font.family
    font.pixelSize: Style.font.body
  }

  // With a socket of its own, so it is there only while it is shown.
  Loader {
    id: arrange
    active: root.currentVerb === "arrange"
    visible: active
    width: parent.width
    sourceComponent: Component {
      ArrangePane {
        width: arrange.width
        strings: root.strings
        onKeyboardNeeded: root.keyboardNeeded()
      }
    }
  }
}
