import QtQuick
import qs.Commons
import qs.Commons as Commons
import "ArrangeModel.js" as Arrange

// The Arrange view: move, pin and restore the windows of one space. Each wish
// first shows as a draft on the miniature, and only Apply makes it happen.
Column {
  id: root

  required property var strings
  property string chosen: ""

  readonly property var scene: link.scene
  readonly property var draft: link.draft
  readonly property var windows: scene ? scene.windows : []
  readonly property var window: Arrange.find(windows, chosen)
  readonly property bool can: link.ready && window !== null && !window.fullscreen && !window.grouped

  spacing: Style.space(8)

  // A window that closed can't stay chosen.
  onWindowsChanged: if (Arrange.find(windows, chosen) === null) chosen = Arrange.step(windows, "", 1)

  function say(line) {
    return line ? Arrange.fill(strings.t(line[0]), line[1]) : ""
  }

  function change(kind, more) {
    var wish = { change: kind, window: chosen }
    for (var key in more || {}) wish[key] = more[key]
    link.propose(wish)
  }

  function restore(id) {
    link.propose({ change: "restore", layout: id })
  }

  function show(space) {
    link.drop()
    link.look(space)
  }

  function refresh() { link.look(link.space) }

  // Returns whether the key was one of this view's.
  function key(event) {
    var go = { [Qt.Key_Left]: [-1, 0], [Qt.Key_Right]: [1, 0], [Qt.Key_Up]: [0, -1], [Qt.Key_Down]: [0, 1] }[event.key]
    var ctrl = !!(event.modifiers & Qt.ControlModifier)
    var enter = event.key === Qt.Key_Return || event.key === Qt.Key_Enter
    if (enter) {
      if (!event.isAutoRepeat) link.apply()
      return true
    }
    if (event.key === Qt.Key_Escape && draft !== null) {
      link.drop()
      return true
    }
    if (event.key === Qt.Key_Tab || event.key === Qt.Key_Backtab) {
      link.drop()
      chosen = Arrange.step(windows, chosen, event.key === Qt.Key_Backtab || (event.modifiers & Qt.ShiftModifier) ? -1 : 1)
      return true
    }
    if (ctrl && event.key >= Qt.Key_1 && event.key <= Qt.Key_9) {
      if (can) change("space", { space: event.key - Qt.Key_0 })
      return true
    }
    if (ctrl || (event.modifiers & (Qt.AltModifier | Qt.MetaModifier))) return false
    if (go && window !== null) {
      if (can) link.propose(Arrange.moveByKey(scene, link.wish, chosen, go[0], go[1]))
      return true
    }
    if (event.isAutoRepeat || !link.ready) return false
    switch (event.key) {
      case Qt.Key_P:
        if (can) change(window.pinned ? "unpin" : "pin")
        return true
      case Qt.Key_F:
        if (can) change(window.floating ? "tile" : "place", window.floating ? {} : { place: window.place })
        return true
      case Qt.Key_U:
        if (scene.undo) link.propose({ change: "undo" })
        return true
      case Qt.Key_O:
        if (scene.saved.length > 0) restore(Arrange.nextLayout(scene, link.wish))
        return true
      case Qt.Key_S:
        link.save()
        return true
    }
    return false
  }

  signal keyboardNeeded()

  ArrangeLink {
    id: link
    onMoved: root.keyboardNeeded()
  }

  // The space that is shown, and the others.
  Flow {
    visible: root.scene !== null
    width: parent.width
    spacing: Style.space(6)

    Repeater {
      model: root.scene ? root.scene.spaces : []

      ArrangeButton {
        required property int modelData
        label: root.say([modelData === root.scene.shown ? "arrange.space_here" : "arrange.space", [modelData]])
        strong: modelData === root.scene.space
        enabled: link.ready
        onChosen: root.show(modelData)
      }
    }
  }

  // Why nothing can be done, or what came of the last wish.
  Rectangle {
    readonly property bool offline: link.serviceState === "unavailable"
    visible: offline || link.note !== null
    width: parent.width
    height: visible ? noteLabel.implicitHeight + Style.space(12) : 0
    radius: Style.space(8)
    color: offline || link.noteBad ? "#33261E" : "transparent"
    border.width: 1
    border.color: offline || link.noteBad ? "#F4B886" : (Commons.Color.popups.border || "#2A3252")

    PlainText {
      id: noteLabel
      anchors.left: parent.left
      anchors.right: parent.right
      anchors.verticalCenter: parent.verticalCenter
      anchors.margins: Style.space(6)
      wrapMode: Text.WordWrap
      text: (parent.offline ? root.strings.t(root.scene === null ? "arrange.offline" : "arrange.offline_outdated") : "")
        + (parent.offline && link.note !== null ? " " : "") + root.say(link.note)
      color: parent.offline || link.noteBad ? "#F5F5FF" : Commons.Color.popups.text
      font.family: Style.font.family
      font.pixelSize: Style.font.body
    }
  }

  PlainText {
    visible: text !== ""
    width: parent.width
    wrapMode: Text.WordWrap
    text: root.scene === null ? (link.serviceState === "loading" ? root.strings.t("arrange.loading") : "")
      : root.windows.length === 0 ? root.strings.t("arrange.empty") : ""
    color: Commons.Color.popups.textMuted || "#AEB7D0"
    font.family: Style.font.family
    font.pixelSize: Style.font.body
  }

  ArrangeMap {
    visible: root.windows.length > 0
    width: parent.width
    opacity: link.ready ? 1 : 0.45
    strings: root.strings
    windows: root.windows
    after: Arrange.withDraft(root.windows, root.draft)
    drafting: root.draft !== null
    chosen: root.chosen
    aspect: root.scene ? root.scene.width / root.scene.height : 1.6
    canDrag: link.ready
    onPicked: function(id) { root.chosen = id }
    onDropped: function(id, x, y, px, py) { link.propose(Arrange.moveByDrag(root.scene, id, x, y, px, py)) }
  }

  // The draft: what would happen, and the only way to make it happen.
  Rectangle {
    visible: root.draft !== null
    width: parent.width
    height: visible ? draftCol.implicitHeight + Style.space(16) : 0
    radius: Style.space(8)
    color: Commons.Color.popups.surface || "#1F2640"
    border.width: 1
    border.color: Commons.Color.accent || "#BCAFFF"

    Column {
      id: draftCol
      anchors.left: parent.left
      anchors.right: parent.right
      anchors.top: parent.top
      anchors.margins: Style.space(8)
      spacing: Style.space(6)

      Repeater {
        model: root.draft ? Arrange.draftLines(root.draft) : []

        PlainText {
          required property var modelData
          required property int index
          width: draftCol.width
          wrapMode: Text.WordWrap
          text: root.say(modelData)
          color: index === 0 ? Commons.Color.popups.text : (Commons.Color.popups.textMuted || "#AEB7D0")
          font.family: Style.font.family
          font.pixelSize: index === 0 ? Style.font.body : Math.max(10, Style.font.body - 1)
          font.bold: index === 0
        }
      }

      Row {
        spacing: Style.space(8)
        width: parent.width

        ArrangeButton {
          label: root.strings.t("arrange.apply")
          shortcut: root.strings.t("arrange.key.enter")
          strong: true
          enabled: link.ready && !link.busy
          onChosen: link.apply()
        }
        ArrangeButton {
          label: root.strings.t("arrange.cancel")
          shortcut: root.strings.t("arrange.key.esc")
          onChosen: link.drop()
        }
      }
    }
  }

  // The chosen window.
  PlainText {
    visible: root.window !== null
    width: parent.width
    text: root.window ? root.window.name + (root.window.title !== "" ? " · " + root.window.title : "") : ""
    color: Commons.Color.popups.text
    font.family: Style.font.family
    font.pixelSize: Style.font.body
    font.bold: true
  }

  Flow {
    visible: root.window !== null
    width: parent.width
    spacing: Style.space(6)

    ArrangeButton {
      label: root.strings.t(root.window && root.window.pinned ? "arrange.unpin" : "arrange.pin")
      shortcut: "P"
      enabled: root.can
      onChosen: root.change(root.window.pinned ? "unpin" : "pin")
    }
    ArrangeButton {
      label: root.strings.t(root.window && root.window.floating ? "arrange.tile" : "arrange.float")
      shortcut: "F"
      enabled: root.can && !(root.window.floating && root.scene.layout === "freeform")
      onChosen: root.change(root.window.floating ? "tile" : "place", root.window.floating ? {} : { place: root.window.place })
    }

    Repeater {
      model: root.scene ? Arrange.targets(root.scene).filter(function(s) { return s !== root.scene.space }) : []

      ArrangeButton {
        required property int modelData
        label: root.say(["arrange.to_space", [modelData]])
        enabled: root.can && !root.window.pinned
        onChosen: root.change("space", { space: modelData })
      }
    }
  }

  PlainText {
    visible: root.window !== null
    width: parent.width
    wrapMode: Text.WordWrap
    text: root.strings.t("arrange.keys")
    color: Commons.Color.popups.textMuted || "#AEB7D0"
    font.family: Style.font.family
    font.pixelSize: Math.max(10, Style.font.body - 2)
  }

  // Whole layouts.
  Flow {
    visible: root.scene !== null
    width: parent.width
    spacing: Style.space(6)

    ArrangeButton {
      label: root.strings.t("arrange.save")
      shortcut: "S"
      enabled: link.ready && !link.busy && root.windows.length > 0
      onChosen: link.save()
    }
    ArrangeButton {
      label: root.strings.t("arrange.undo")
      shortcut: "U"
      enabled: link.ready && root.scene.undo
      onChosen: link.propose({ change: "undo" })
    }
  }

  Repeater {
    model: root.scene ? root.scene.saved : []

    Item {
      id: savedRow
      required property var modelData
      width: root.width
      height: Style.space(30)

      PlainText {
        anchors.left: parent.left
        anchors.right: restoreButton.left
        anchors.rightMargin: Style.space(8)
        anchors.verticalCenter: parent.verticalCenter
        text: root.say(Arrange.layoutLine(savedRow.modelData)) + " · "
          + new Date(savedRow.modelData.saved_at * 1000).toLocaleString(Qt.locale(), Locale.ShortFormat)
        color: Commons.Color.popups.text
        font.family: Style.font.family
        font.pixelSize: Style.font.body
      }

      ArrangeButton {
        id: restoreButton
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        label: root.strings.t("arrange.restore")
        shortcut: savedRow.modelData.id === (root.scene.saved[0] || {}).id ? "O" : ""
        enabled: link.ready
        onChosen: root.restore(savedRow.modelData.id)
      }
    }
  }
}
