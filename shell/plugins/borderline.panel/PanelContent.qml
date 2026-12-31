import QtQuick
import Quickshell
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model
import "Notices.js" as Notices
import "Look.js" as Look
import "Skin.js" as Skin

// Border-line's panel: a notification centre for the agents that runs from the
// keyboard alone (Notices.js has the keys). It shows, moves through, reads and
// dismisses cards, and never answers an agent. Make and Arrange are switched
// off; with the bar's setting moreTabs they come back as tabs 2 and 3.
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
  property bool moreTabs: false
  // Marks of dismissed cards, from Notices.dismiss. The bar keeps them, so all
  // screens agree.
  property var dismissed: ({})
  // The chosen card by its key, and where it was, so a card that goes away
  // passes the choice to the one after it.
  property string chosenKey: ""
  property int chosenAt: 0
  property string readingKey: ""

  signal verbChosen(string verb)
  signal focusRequested(string itemId)
  signal backRequested()
  signal refreshRequested()
  signal closeRequested()
  signal keyboardNeeded()
  signal dismissRequested(var item)
  signal undoRequested()
  // Where the chosen card is, in this item's own coordinates, so the panel can
  // scroll it into view.
  signal showRequested(real y, real h)

  readonly property bool canGoBack: focusEnabled && hasPriorWindow
  readonly property string currentVerb: Model.shownVerb(activeVerb, moreTabs)
  readonly property var shown: Notices.visible(items, dismissed)
  readonly property int hidden: items.length - shown.length
  readonly property int chosenIndex: Notices.chosenIndex(shown, chosenKey, chosenAt)
  readonly property var chosenItem: chosenIndex >= 0 ? shown[chosenIndex] : null
  readonly property bool readingChosen: chosenItem !== null && readingKey === chosenItem.key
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

  function choose(index) {
    if (index < 0 || index >= root.shown.length) return
    root.chosenKey = root.shown[index].key
    root.chosenAt = index
    Qt.callLater(root.reveal)
  }

  function reveal() {
    var card = cards.itemAt(root.chosenIndex)
    if (card === null) return
    var at = card.mapToItem(root, 0, 0)
    root.showRequested(at.y, card.height)
  }

  // One key on the list of cards. True when it did something.
  function act(action) {
    var item = root.chosenItem
    switch (action) {
      case "down": case "up": case "first": case "last":
        root.choose(Notices.moved(root.shown.length, root.chosenIndex, action))
        return root.shown.length > 0
      case "read":
        if (item === null) return false
        root.readingKey = root.readingChosen ? "" : item.key
        Qt.callLater(root.reveal)
        return true
      case "dismiss":
        if (item === null) return false
        // The choice goes on to the card after it, or the one before the last.
        var at = root.chosenIndex
        var next = root.shown[at + 1] || root.shown[at - 1] || null
        root.chosenAt = at
        root.chosenKey = next !== null ? next.key : ""
        if (root.readingKey === item.key) root.readingKey = ""
        root.dismissRequested(item)
        Qt.callLater(root.reveal)
        return true
      case "undo":
        if (root.hidden === 0) return false
        root.undoRequested()
        return true
      case "go":
        if (!Model.canFocusItem(item, root.queueStale, root.focusEnabled)) return false
        root.focusRequested(item.id)
        return true
      case "back":
        if (!root.canGoBack) return false
        root.backRequested()
        return true
      case "refresh":
        root.refreshRequested()
        return true
      case "close":
        root.closeRequested()
        return true
    }
    return false
  }

  Keys.onPressed: function(event) {
    if (arrange.item !== null && arrange.item.key(event)) {
      event.accepted = true
    } else if (root.moreTabs && event.key === Qt.Key_1) {
      root.verbChosen("do")
      event.accepted = true
    } else if (root.moreTabs && event.key === Qt.Key_2) {
      root.verbChosen("make")
      event.accepted = true
    } else if (root.moreTabs && event.key === Qt.Key_3) {
      root.verbChosen("arrange")
      event.accepted = true
    } else if (event.key === Qt.Key_R && arrange.item !== null) {
      arrange.item.refresh()
      root.refreshRequested()
      event.accepted = true
    } else if (root.currentVerb === "do") {
      event.accepted = root.act(Notices.keyAction(event.key, event.modifiers))
    } else if (event.key === Qt.Key_B && root.canGoBack) {
      root.backRequested()
      event.accepted = true
    }
  }

  spacing: Style.space(12)

  // The skin that is on, if any.
  SkinSource { id: theSkin }

  // Header row: Border-line title + pilot scope badge.
  Row {
    width: parent.width
    spacing: Style.space(8)

    HeadingText {
      skin: theSkin.skin
      family: theSkin.family
      text: root.strings.t("panel.title")
      color: Commons.Color.popups.text
      font.pixelSize: skin !== null && family !== "" ? Skin.headingSize(skin, Style.font.subtitle) : Style.font.subtitle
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

  // Three-verb selector: Do / Make / Arrange, only while moreTabs is on.
  Row {
    visible: root.moreTabs
    width: parent.width
    spacing: Style.space(8)

    Repeater {
      model: Model.shownVerbs(root.moreTabs)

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

    // Nobody is there, so somebody sleeps.
    Image {
      visible: theSkin.skin !== null && root.items.length === 0 && root.emptyKey === "empty.queue"
      width: 72
      height: visible ? 72 : 0
      smooth: false
      source: visible ? Skin.pictureOf(theSkin.skin, "", "asleep") : ""
    }

    PlainText {
      visible: root.items.length === 0 && root.emptyKey !== ""
      width: parent.width
      text: root.emptyKey !== "" ? root.strings.t(root.emptyKey) : ""
      color: Look.quiet(Commons.Color.popups)
      font.family: Style.font.family
      font.pixelSize: Style.font.body
    }

    Repeater {
      id: cards
      // A card stays the same one while its agent changes. Otherwise a change
      // between press and release would lose the click.
      model: ScriptModel {
        values: root.shown
        objectProp: "key"
      }

      CardSlot {
        required property var modelData
        required property int index
        skin: theSkin.skin
        family: theSkin.family
        width: parent.width
        item: modelData
        strings: root.strings
        chosen: index === root.chosenIndex
        reading: modelData.key === root.readingKey
        focusEnabled: root.focusEnabled
        queueStale: root.queueStale
        onPicked: root.choose(index)
        onGoRequested: function(itemId) { root.focusRequested(itemId) }
      }
    }

    PlainText {
      visible: root.hidden > 0
      width: parent.width
      wrapMode: Text.WordWrap
      text: root.strings.tn("panel.hidden", root.hidden).arg(root.hidden)
      color: Look.quiet(Commons.Color.popups)
      font.family: Style.font.family
      font.pixelSize: Math.max(10, Style.font.body - 1)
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

  KeyHints {
    visible: root.currentVerb === "do"
    width: parent.width
    strings: root.strings
    hints: Notices.hints({
      count: root.shown.length,
      reading: root.readingChosen,
      hidden: root.hidden,
      canGo: Model.canFocusItem(root.chosenItem, root.queueStale, root.focusEnabled),
      canGoBack: root.canGoBack
    })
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
