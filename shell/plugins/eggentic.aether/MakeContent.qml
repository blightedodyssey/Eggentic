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

  // Brings what has the keyboard into view. The panel around this scrolls.
  function reveal() {
    var item = root.Window.activeFocusItem
    var view = root.parent
    while (view && view.contentY === undefined) view = view.parent
    if (!item || !view) return
    var top = item.mapToItem(view.contentItem, 0, 0).y
    var margin = Style.space(12)
    if (top - margin < view.contentY) view.contentY = Math.max(0, top - margin)
    else if (top + item.height + margin > view.contentY + view.height) {
      view.contentY = Math.max(0, Math.min(view.contentHeight - view.height, top + item.height + margin - view.height))
    }
  }

  function toTop() {
    var view = root.parent
    while (view && view.contentY === undefined) view = view.parent
    if (view) view.contentY = 0
  }

  Keys.onEscapePressed: root.closeRequested()

  Connections {
    target: root.Window.window
    function onActiveFocusItemChanged() { root.reveal() }
  }

  Connections {
    target: root.link
    function onPageChanged() {
      root.toTop()
      root.forceActiveFocus()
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
