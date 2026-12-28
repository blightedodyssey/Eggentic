import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// Isolated AETHER pilot bar widget.
// - No polling loop, timer, or background process at idle. A failed or
//   stale fetch is tried again three times, then the widget waits for the person.
// - Read-only aether.ipc.v1 Unix-socket snapshot fetch when the bar starts, when
//   the panel opens, and on Refresh (never outside a live bar).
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
  property var queueItems: []
  property int snapshotEpoch: 0
  // "loading" until the first fetch ends, then how the last one ended:
  // "ready" or "unavailable".
  property string serviceState: "loading"
  property bool fetching: false
  property int retriesLeft: 0
  property int hiddenCount: 0

  readonly property int clampedPending: Model.clampCount(pendingCount)
  readonly property bool opened: popupOpen
  readonly property string ipcSocketPath: {
    var rt = Quickshell.env("XDG_RUNTIME_DIR") || ""
    return rt !== "" ? (rt + "/aether/aether.sock") : ""
  }

  function requestSnapshot() {
    root.retriesLeft = 3
    root.fetch()
  }

  // Each monitor has its own copy of this widget, and they must agree.
  function requestSnapshotEverywhere() {
    root.broadcast("requestSnapshot")
  }

  function fetch() {
    if (!root.liveIpcEnabled || root.bar === null || root.fetching) return
    root.fetching = true
    if (root.ipcSocketPath === "") root.finishFetch(false)
    else ipcSocket.connected = true
  }

  // Records how the current fetch ended. After a failure the cards on show
  // count as stale.
  function finishFetch(ok) {
    if (!root.fetching) return
    root.fetching = false
    root.serviceState = ok ? "ready" : "unavailable"
    if (!ok) root.queueStale = true
  }

  function open() {
    popupOpen = true
    requestSnapshotEverywhere()
  }

  function close() {
    popupOpen = false
  }

  function togglePanel() {
    popupOpen = !popupOpen
    if (popupOpen) requestSnapshotEverywhere()
  }

  // The bar hands itself over only after it has created the widget, so this,
  // not Component.onCompleted, is where a live bar first shows. The call waits
  // until the bar lists this widget too, so a new monitor updates the others.
  onBarChanged: Qt.callLater(root.requestSnapshotEverywhere)

  // One-shot read-only aether.ipc.v1 client: connects on demand, completes
  // hello -> hello_ack -> get_snapshot -> queue_snapshot, then disconnects so
  // idle widgets hold zero open sockets, timers, or polling loops.
  Socket {
    id: ipcSocket
    path: root.ipcSocketPath
    connected: false

    onConnectedChanged: {
      if (connected) {
        write(Model.buildClientFrame("hello"))
        flush()
      } else {
        root.finishFetch(false)
      }
    }
    // Never disconnect in here. Quickshell 0.3 drops the socket itself right
    // after this handler, and takes the whole shell down if it is already gone.
    onError: root.finishFetch(false)

    parser: SplitParser {
      splitMarker: "\n"
      onRead: function(line) {
        if (!root.fetching) return
        var frame = Model.parseIpcFrame(String(line))
        if (frame.ok && frame.kind === "hello_ack") {
          ipcSocket.write(Model.buildClientFrame("get_snapshot"))
          ipcSocket.flush()
          return
        }
        var answered = frame.ok && frame.kind === "queue_snapshot"
        if (answered) {
          root.queueItems = frame.items
          root.snapshotEpoch = frame.epoch
          root.queueStale = frame.stale
          root.hiddenCount = frame.hidden
          root.pendingCount = frame.actionable
          root.previewSummary = Model.firstActionableText(frame.items)
        }
        root.finishFetch(answered)
        ipcSocket.connected = false
      }
    }
  }

  // Runs only while an answer is due, so a service that hangs is reported too.
  Timer {
    interval: 3000
    running: root.fetching
    onTriggered: {
      root.finishFetch(false)
      ipcSocket.connected = false
    }
  }

  // The service can start after the bar, and its first list can still be stale.
  Timer {
    interval: 5000
    running: root.queueStale && !root.fetching && root.retriesLeft > 0
    onTriggered: {
      root.retriesLeft--
      root.fetch()
    }
  }

  Commons.Translations {
    id: tr
    directory: Qt.resolvedUrl("i18n")
  }

  readonly property string barLabelText: {
    if (root.serviceState === "unavailable") return tr.t("bar.offline")
    if (root.queueStale) return tr.t("bar.stale")
    if (root.clampedPending > 0) {
      return "\u2022 " + tr.tn("bar.needs_you", root.clampedPending).arg(Commons.I18n.formatNumber(root.clampedPending))
    }
    return tr.t("bar.idle")
  }

  readonly property string safeTooltipText: {
    if (root.serviceState === "unavailable") return Model.sanitizeText(tr.t("tooltip.offline"), Model.MAX_TOOLTIP_LEN)
    if (root.queueStale) return Model.sanitizeText(tr.t("tooltip.stale"), Model.MAX_TOOLTIP_LEN)
    if (root.clampedPending > 0) {
      var detail = Model.sanitizeText(root.previewSummary, Model.MAX_TITLE_LEN)
      return Model.sanitizeText(
        tr.tn("tooltip.pending", root.clampedPending)
          .arg(Commons.I18n.formatNumber(root.clampedPending))
          .arg(detail),
        Model.MAX_TOOLTIP_LEN
      )
    }
    var key = root.serviceState === "loading" ? "tooltip.loading"
      : root.queueItems.length === 0 ? "tooltip.empty" : "tooltip.idle"
    return Model.sanitizeText(tr.t(key), Model.MAX_TOOLTIP_LEN)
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
            serviceState: root.serviceState
            queueStale: root.queueStale
            focusEnabled: root.focusEnabled
            hasPriorWindow: root.hasPriorWindow
            items: root.queueItems
            hiddenCount: root.hiddenCount
            onVerbChosen: function(v) { root.activeVerb = v }
            onRefreshRequested: root.requestSnapshotEverywhere()
          }
        }
      }
    }
  }
}
