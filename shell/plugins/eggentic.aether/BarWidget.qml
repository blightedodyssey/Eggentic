import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// Isolated AETHER pilot bar widget.
// - No polling loop, timer, or background process at idle.
// - Popup panel is created on demand only when clicked in a live bar.
// - Dynamic text passed to shared tooltip sinks is neutralized through Model.js.
BarWidget {
  id: root
  moduleName: "eggentic.aether"
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  // Previewable properties for `omarchy agent look plugin --set ...`.
  property int pendingCount: 0
  property bool queueStale: false
  property bool focusEnabled: false
  property bool hasPriorWindow: false
  property string activeVerb: "do"
  property string previewSummary: ""
  property bool popupOpen: false

  readonly property int clampedPending: Model.clampCount(pendingCount)
  readonly property bool opened: popupOpen

  function open() {
    popupOpen = true
  }

  function close() {
    popupOpen = false
  }

  function togglePanel() {
    popupOpen = !popupOpen
  }

  Commons.Translations {
    id: tr
    directory: Qt.resolvedUrl("i18n")
  }

  readonly property string barLabelText: {
    if (root.queueStale) return tr.t("bar.stale")
    if (root.clampedPending > 0) {
      return "\u2022 " + tr.tn("bar.needs_you", root.clampedPending).arg(Commons.I18n.formatNumber(root.clampedPending))
    }
    return tr.t("bar.idle")
  }

  readonly property string safeTooltipText: {
    if (root.queueStale) return Model.sanitizeText(tr.t("tooltip.stale"), Model.MAX_TOOLTIP_LEN)
    if (root.clampedPending > 0) {
      var detail = Model.sanitizeText(root.previewSummary !== "" ? root.previewSummary : "fixture", Model.MAX_TITLE_LEN)
      return Model.sanitizeText(
        tr.tn("tooltip.pending", root.clampedPending)
          .arg(Commons.I18n.formatNumber(root.clampedPending))
          .arg(detail),
        Model.MAX_TOOLTIP_LEN
      )
    }
    return Model.sanitizeText(tr.t("tooltip.idle"), Model.MAX_TOOLTIP_LEN)
  }

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.barLabelText
    active: root.clampedPending > 0 || root.queueStale
    dimmed: !active
    tooltipText: root.safeTooltipText

    onPressed: function(mouseButton) {
      if (mouseButton === Qt.LeftButton) {
        root.togglePanel()
      }
    }
  }

  // On-demand KeyboardPanel: instantiated only while open in a live bar so idle
  // widgets hold zero layer-shell windows, offscreen previews load cleanly, and
  // Escape + click-outside dismissal both work on Wayland.
  Loader {
    id: popupLoader
    active: root.popupOpen && root.bar !== null
    sourceComponent: Component {
      KeyboardPanel {
        id: popup
        anchorItem: root
        bar: root.bar
        owner: root
        open: root.popupOpen
        contentWidth: popup.fittedContentWidth(Style.space(380))
        contentHeight: popup.fittedContentHeight(content.implicitHeight)

        PanelKeyCatcher {
          anchors.fill: parent
          onCloseRequested: root.close()

          PanelContent {
            id: content
            width: parent.width
            strings: tr
            activeVerb: root.activeVerb
            queueStale: root.queueStale
            focusEnabled: root.focusEnabled
            hasPriorWindow: root.hasPriorWindow
            onVerbChosen: function(v) { root.activeVerb = v }
            onRefreshRequested: root.queueStale = false
          }
        }
      }
    }
  }
}
