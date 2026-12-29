import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

// One place to type in. It keeps its own text and only reads the draft again
// when that got new values, so typing is never disturbed.
Item {
  id: root

  property string value: ""
  property int epoch: 0
  property bool tall: false

  signal edited(string text)

  implicitHeight: tall ? area.height : line.implicitHeight
  height: implicitHeight

  function read() {
    if (root.tall) edit.text = root.value
    else line.text = root.value
  }

  function startTyping() {
    (root.tall ? edit : line).forceActiveFocus()
  }

  onEpochChanged: root.read()
  Component.onCompleted: root.read()

  TextField {
    id: line
    visible: !root.tall
    enabled: visible
    width: parent.width
    foreground: Commons.Color.popups.text
    onTextEdited: root.edited(text)
  }

  // In the look of the kit's own TextField, which has only one line.
  BorderSurface {
    id: area
    readonly property var spec: Border.controlSpecOr(edit.activeFocus ? "field-focus" : "field",
      Border.controlSpec(edit.activeFocus ? "focus" : "normal", Commons.Color.popups.text, Commons.Color.accent))
    visible: root.tall
    width: parent.width
    height: Math.max(Style.space(56), edit.implicitHeight + Style.space(12))
    radius: Style.cornerRadius
    color: Style.controlFill(edit.activeFocus, false, Commons.Color.popups.text, Commons.Color.accent)
    borderSpec: spec

    TextEdit {
      id: edit
      enabled: root.tall
      anchors.fill: parent
      anchors.margins: Style.space(6)
      anchors.leftMargin: Style.spacing.controlPaddingX
      textFormat: TextEdit.PlainText
      wrapMode: TextEdit.Wrap
      selectByMouse: true
      activeFocusOnTab: true
      color: Commons.Color.popups.text
      selectionColor: Style.selectionFillFor(Commons.Color.popups.text, Commons.Color.accent)
      selectedTextColor: color
      font.family: Style.font.family
      font.pixelSize: Style.font.body
      onTextChanged: if (activeFocus && text !== root.value) root.edited(text)
      // Tab goes on to the next field, as everywhere else in the form.
      Keys.onTabPressed: function(event) { nextItemInFocusChain(true).forceActiveFocus(Qt.TabFocusReason) }
      Keys.onBacktabPressed: function(event) { nextItemInFocusChain(false).forceActiveFocus(Qt.BacktabFocusReason) }
    }
  }
}
