import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// Isolated AETHER pilot bar widget.
// - No polling loop, timer, or background process at idle.
// - On-demand read-only aether.ipc.v1 Unix-socket snapshot fetch (when in a live bar).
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
  property bool liveIpcEnabled: true
  property var queueItems: Model.fixtureItems()
  property int snapshotEpoch: 0

  readonly property int clampedPending: Model.clampCount(pendingCount)
  readonly property bool opened: popupOpen
  readonly property string ipcSocketPath: {
    var rt = Quickshell.env("XDG_RUNTIME_DIR") || ""
    return rt !== "" ? (rt + "/aether/aether.sock") : ""
  }

  function requestSnapshot() {
    if (!root.liveIpcEnabled || root.bar === null || root.ipcSocketPath === "") return
    ipcSocket.connected = false
    ipcSocket.connected = true
  }

  function open() {
    popupOpen = true
    requestSnapshot()
  }

  function close() {
    popupOpen = false
  }

  function togglePanel() {
    popupOpen = !popupOpen
    if (popupOpen) requestSnapshot()
  }

  Component.onCompleted: {
    if (root.bar !== null && root.liveIpcEnabled) {
      requestSnapshot()
    }
  }

  // One-shot read-only aether.ipc.v1 client: connects on demand, completes
  // hello -> hello_ack -> get_snapshot -> queue_snapshot, then disconnects so
  // idle widgets hold zero open sockets, timers, or polling loops.
  Socket {
    id: ipcSocket
    path: root.ipcSocketPath
    connected: false

    onConnectedChanged: {
      if (connected) {
        var hello = Model.buildClientFrame("hello")
        if (hello !== null) {
          write(hello)
          flush()
        } else {
          connected = false
        }
      }
    }

    parser: SplitParser {
      splitMarker: "\n"
      onRead: function(line) {
        var frame = Model.parseIpcFrame(String(line))
        if (!frame.ok) {
          root.queueStale = true
          ipcSocket.connected = false
          return
        }
        if (frame.kind === "hello_ack" && frame.readOnly === true) {
          var req = Model.buildClientFrame("get_snapshot")
          if (req !== null) {
            ipcSocket.write(req)
            ipcSocket.flush()
          } else {
            ipcSocket.connected = false
          }
          return
        }
        if (frame.kind === "queue_snapshot") {
          root.queueItems = frame.items
          root.snapshotEpoch = frame.epoch
          root.queueStale = frame.stale
          root.pendingCount = Model.countActionable(frame.items)
          root.previewSummary = frame.items.length > 0 ? frame.items[0].summary : ""
          ipcSocket.connected = false
          return
        }
        if (frame.kind === "error") {
          root.queueStale = true
          ipcSocket.connected = false
        }
      }
    }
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
            items: root.queueItems
            onVerbChosen: function(v) { root.activeVerb = v }
            onRefreshRequested: root.requestSnapshot()
          }
        }
      }
    }
  }
}
