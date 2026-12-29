import QtQuick
import QtQuick.Window
import qs.Commons
import qs.Commons as Commons

// The Make tab: a list of tools, the form of one, and the review before a yes.
FocusScope {
  id: root

  required property var link

  signal closeRequested()

  implicitHeight: column.implicitHeight

  // The panel around this scrolls.
  function view() {
    var item = root.parent
    while (item && item.contentY === undefined) item = item.parent
    return item
  }

  function scrollTo(y) {
    var view = root.view()
    if (view) view.contentY = Math.max(0, Math.min(view.contentHeight - view.height, y))
  }

  // Brings what has the keyboard into view.
  function reveal() {
    var item = root.Window.activeFocusItem
    var view = root.view()
    if (!item || !view || item === root) return
    var top = item.mapToItem(view.contentItem, 0, 0).y
    var margin = Style.space(12)
    if (top - margin < view.contentY) root.scrollTo(top - margin)
    else if (top + item.height + margin > view.contentY + view.height) root.scrollTo(top + item.height + margin - view.height)
  }

  // The keyboard goes to the first place to type in. Without one it stays here,
  // where its keys scroll.
  function begin() {
    if (root.link.page !== "form" || !root.typeIn(column)) root.forceActiveFocus()
  }

  function typeIn(item) {
    if (!item || !item.visible || !item.enabled) return false
    if (typeof item.startTyping === "function") {
      item.startTyping()
      return true
    }
    for (var i = 0; i < item.children.length; i++) if (root.typeIn(item.children[i])) return true
    return false
  }

  // Keys that no field has used.
  Keys.onPressed: function(event) {
    var view = root.view()
    if (!view) return
    var page = view.height * 0.9
    var by = { [Qt.Key_Up]: -Style.space(60), [Qt.Key_Down]: Style.space(60), [Qt.Key_PageUp]: -page, [Qt.Key_PageDown]: page }[event.key]
    if (event.key === Qt.Key_Escape) root.closeRequested()
    else if (by !== undefined) root.scrollTo(view.contentY + by)
    else if (event.key === Qt.Key_Home) root.scrollTo(0)
    else if (event.key === Qt.Key_End) root.scrollTo(view.contentHeight)
    else return
    event.accepted = true
  }

  Connections {
    target: root.Window.window
    function onActiveFocusItemChanged() { root.reveal() }
  }

  Connections {
    target: root.link
    function onPageChanged() {
      root.scrollTo(0)
      root.forceActiveFocus()
      Qt.callLater(root.begin) // The new page is not there yet.
    }
  }

  Commons.Translations {
    id: tr
    directory: Qt.resolvedUrl("i18n/make")
  }

  Column {
    id: column
    width: parent.width
    spacing: Style.space(12)

    MakeBox {
      visible: text !== ""
      width: parent.width
      warns: true
      text: root.link.phase === "offline" ? tr.t("make.offline") : root.link.error
    }

    MakeButton {
      visible: root.link.phase === "offline"
      text: tr.t("make.retry")
      onClicked: root.link.start()
    }

    MakeLabel {
      width: parent.width
      visible: text !== ""
      quiet: true
      text: {
        if (root.link.phase === "loading") return tr.t("make.loading")
        if (root.link.busy) return tr.t("make.working")
        return root.link.notice !== "" ? tr.t(root.link.notice) : ""
      }
    }

    Loader {
      width: parent.width
      active: root.link.phase !== "loading" || root.link.page !== "list"
      sourceComponent: root.link.page === "review" ? review : root.link.page === "form" ? form : list
    }
  }

  Component {
    id: list
    MakeList {
      link: root.link
      strings: tr
    }
  }

  Component {
    id: form
    MakeForm {
      link: root.link
      strings: tr
    }
  }

  Component {
    id: review
    MakeReview {
      link: root.link
      strings: tr
    }
  }
}
