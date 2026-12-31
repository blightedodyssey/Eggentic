import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model
import "Notices.js" as Notices

// Isolated Border-line pilot bar widget.
// - No polling loop, timer, or background process at idle. While the bar lives,
//   one read-only borderline.ipc.v1 Unix socket stays open, and the service sends
//   every change through it (never outside a live bar).
// - A lost connection is tried again three times, then the widget waits for the
//   person. Opening the panel and Refresh ask whether the service still answers.
// - Popup panel is created on demand only when clicked in a live bar.
// - Dynamic text passed to shared tooltip sinks is neutralized through Model.js.
BarWidget {
  id: root
  moduleName: "borderline.panel"
  // The egg sits before the label on a bar across the screen, and above it on
  // one along its side.
  readonly property bool vertical: root.bar !== null && root.bar.vertical === true
  readonly property real markInset: Style.spaceReal(5)
  implicitWidth: vertical ? button.implicitWidth : markInset + mark.implicitWidth + button.implicitWidth
  implicitHeight: vertical ? markInset + mark.implicitHeight + button.implicitHeight : button.implicitHeight

  // Previewable properties for `omarchy agent look plugin --set ...`.
  property int pendingCount: 0
  property bool queueStale: false
  // Off until its cases have passed on a real desktop. Omarchy can switch it:
  // omarchy bar set borderline.panel focusEnabled true --json
  property bool focusEnabled: setting("focusEnabled", false) === true
  property bool hasPriorWindow: false
  // Make and Arrange are switched off and their code kept. Omarchy can bring
  // them back: omarchy bar set borderline.panel moreTabs true --json
  property bool moreTabs: setting("moreTabs", false) === true
  // Cards dismissed in the panel, by Notices.markOf. Kept in memory only, and
  // only while the card is the same: one that changes comes back.
  property var dismissed: ({})
  property string activeVerb: "do"
  property string previewSummary: ""
  property bool popupOpen: false
  property bool liveIpcEnabled: true
  property var queueItems: []
  property int snapshotEpoch: 0
  // "loading" until the service first answers or fails to, then "ready" or
  // "unavailable".
  property string serviceState: "loading"
  // An answer is due.
  property bool fetching: false
  property int retriesLeft: 0
  // Why the last click led nowhere, as a string key; "" when there is nothing
  // to say.
  property string notice: ""

  readonly property int clampedPending: Model.clampCount(pendingCount)
  readonly property bool opened: popupOpen
  readonly property string ipcSocketPath: {
    var rt = Quickshell.env("XDG_RUNTIME_DIR") || ""
    return rt !== "" ? (rt + "/borderline/borderline.sock") : ""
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
    if (root.ipcSocketPath === "") root.lost()
    else if (ipcSocket.connected) ipcSocket.send("get_snapshot")
    else ipcSocket.connected = true
  }

  function show(frame) {
    root.queueItems = frame.items
    root.snapshotEpoch = frame.epoch
    root.queueStale = frame.stale
    root.dismissed = Notices.prune(frame.items, root.dismissed)
    root.recount()
    root.fetching = false
    root.serviceState = "ready"
    root.retriesLeft = 3
  }

  // What the bar says needs the person leaves out the cards they dismissed.
  function recount() {
    var shown = Notices.visible(root.queueItems, root.dismissed)
    root.pendingCount = Model.countActionable(shown)
    root.previewSummary = Model.firstActionableText(shown)
  }

  // Each monitor has its own copy of this widget, and all of them hide the same
  // cards.
  function everyWidget() {
    return root.bar !== null && typeof root.bar.moduleWidgets === "function"
      ? root.bar.moduleWidgets(root.moduleName) : [root]
  }

  function setDismissed(next) {
    var all = root.everyWidget()
    for (var i = 0; i < all.length; i++) {
      if (!all[i]) continue
      all[i].dismissed = next
      all[i].recount()
    }
  }

  // Nothing comes from the service any more, so the cards on show are stale.
  function lost() {
    root.fetching = false
    root.serviceState = "unavailable"
    root.queueStale = true
  }

  function open() {
    popupOpen = true
    requestSnapshotEverywhere()
  }

  function close() {
    popupOpen = false
  }

  // A click on "Go to it" or "Back". It is a command of its own, because the
  // service's socket only tells and never acts. The panel closes first: while it
  // has the keyboard, no window can get it.
  function go(args) {
    if (!root.focusEnabled || goer.running) return
    root.close()
    goer.verb = args[0]
    goer.answer = ""
    goer.since = Date.now()
    goer.command = [(Quickshell.env("HOME") || "") + "/.local/bin/borderline-panel"].concat(args)
    goer.running = true
  }

  // It went there, or the panel comes back and says why not. When that took
  // long, the person may be typing elsewhere by now, so it says that the next
  // time it opens.
  function arrived() {
    var result = Model.parseClick(goer.answer)
    var all = root.everyWidget()
    if (result.back !== null) for (var i = 0; i < all.length; i++) if (all[i]) all[i].hasPriorWindow = result.back
    if (result.went) return
    root.notice = Model.noticeKey(goer.verb, result.why)
    if (Date.now() - goer.since < 1000) root.open()
  }

  onPopupOpenChanged: if (!popupOpen) notice = ""

  function togglePanel() {
    popupOpen = !popupOpen
    if (popupOpen) requestSnapshotEverywhere()
  }

  // The bar hands itself over only after it has created the widget, so this,
  // not Component.onCompleted, is where a live bar first shows. The call waits
  // until the bar lists this widget too, so a new monitor updates the others.
  onBarChanged: Qt.callLater(root.requestSnapshotEverywhere)

  // Read-only borderline.ipc.v1 client: hello -> hello_ack -> watch, and then a
  // queue_snapshot now and after every change.
  Socket {
    id: ipcSocket
    path: root.ipcSocketPath
    connected: false

    function send(kind) {
      write(Model.buildClientFrame(kind))
      flush()
    }

    onConnectedChanged: {
      if (connected) send("hello")
      else root.lost()
    }
    // Never disconnect in here. Quickshell 0.3 drops the socket itself right
    // after this handler, and takes the whole shell down if it is already gone.
    onError: root.lost()

    parser: SplitParser {
      splitMarker: "\n"
      onRead: function(line) {
        // What came in one piece with the line that made it hang up.
        if (!ipcSocket.connected) return
        var frame = Model.parseIpcFrame(String(line))
        if (frame.ok && frame.kind === "hello_ack") ipcSocket.send("watch")
        else if (frame.ok && frame.kind === "queue_snapshot") root.show(frame)
        else {
          console.warn("borderline.panel: the service said " + frame.error)
          ipcSocket.connected = false
        }
      }
    }
  }

  // Runs only for a click.
  Process {
    id: goer
    property string verb: ""
    property string answer: ""
    property double since: 0
    stdout: StdioCollector { onStreamFinished: goer.answer = text }
    // Also when it couldn't start.
    onRunningChanged: if (!running) Qt.callLater(root.arrived)
  }

  // A command that hangs must not keep the next click from working.
  Timer {
    interval: 8000
    running: goer.running
    onTriggered: goer.signal(9)
  }

  // Runs only while an answer is due, so a service that hangs is reported too.
  Timer {
    interval: 3000
    running: root.fetching
    onTriggered: {
      root.lost()
      ipcSocket.connected = false
    }
  }

  // The service can start after the bar, or start again.
  Timer {
    interval: 5000
    running: root.serviceState === "unavailable" && !root.fetching && root.retriesLeft > 0
    onTriggered: {
      root.retriesLeft--
      root.fetch()
    }
  }

  // Runs Make's own program while its tab is on show, and no longer.
  MakeLink {
    id: maker
    wanted: root.popupOpen && root.bar !== null && Model.shownVerb(root.activeVerb, root.moreTabs) === "make"
  }

  Commons.Translations {
    id: tr
    directory: Qt.resolvedUrl("i18n")
  }

  readonly property string barLabelText: {
    if (root.serviceState === "unavailable") return tr.t("bar.offline")
    if (root.queueStale) return tr.t("bar.stale")
    if (root.clampedPending > 0) {
      return tr.tn("bar.needs_you", root.clampedPending).arg(Commons.I18n.formatNumber(root.clampedPending))
    }
    return tr.t("bar.idle")
  }

  readonly property string safeTooltipText: {
    if (root.serviceState === "unavailable") return Model.sanitizeText(tr.t("tooltip.offline"), Model.MAX_TOOLTIP_LEN)
    if (root.queueStale) return Model.sanitizeText(tr.t("tooltip.stale"), Model.MAX_TOOLTIP_LEN)
    if (root.clampedPending > 0) {
      var detail = Model.sanitizeText(root.previewSummary, Model.MAX_SUMMARY_LEN)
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

  // Border-line's mark, in the bar's own colours: the colour of its text, and
  // the theme's accent for the cheeks. While something needs the person, both
  // take the colour that the label takes then.
  PixelIcon {
    id: mark
    name: "egg"
    room: Style.bar.iconSize
    x: root.vertical ? (root.width - width) / 2 : root.markInset
    y: root.vertical ? root.markInset : (root.height - height) / 2
    color: button.active ? button.activeColor : button.foreground
    secondColor: button.active ? button.activeColor : Commons.Color.accent
    // The hatchling stands in its place once it hatches. Still there, so that
    // a click on the creature opens the panel too.
    opacity: hatchling.showing ? 0 : 1

    MouseArea {
      anchors.fill: parent
      hoverEnabled: true
      cursorShape: Qt.PointingHandCursor
      onEntered: if (root.bar) root.bar.showTooltip(button, button.tooltipText)
      onExited: if (root.bar) root.bar.hideTooltip(button)
      onClicked: root.togglePanel()
    }
  }

  // What hatches from the egg, once a login, over the egg's place. It has no
  // mouse area of its own, so clicks reach the egg's.
  Hatchling {
    id: hatchling
    live: root.bar !== null
    room: Style.bar.iconSize
    x: mark.x + (mark.width - width) / 2
    y: mark.y + (mark.height - height) / 2
    textColor: button.foreground
    accentColor: Commons.Color.accent
    alert: button.active
    alertColor: button.activeColor
  }

  // The label never dims: on an idle bar it has the bar's full text
  // colour, so "Border-line" reads like the rest of the bar.
  WidgetButton {
    id: button
    x: root.vertical ? 0 : mark.x + mark.width
    y: root.vertical ? mark.y + mark.height : 0
    width: root.vertical ? root.width : implicitWidth
    height: root.vertical ? implicitHeight : root.height
    horizontalMargin: 5
    bar: root.bar
    text: root.barLabelText
    active: root.clampedPending > 0 || root.queueStale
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
        focusTarget: content
        contentWidth: popup.fittedContentWidth(Style.space(maker.wanted ? 560 : 380))
        contentHeight: popup.fittedContentHeight(content.implicitHeight)

        PanelKeyCatcher {
          anchors.fill: parent
          // Make has places to type in and moves between them by itself.
          blocked: maker.wanted
          onCloseRequested: root.close()
          onMoveRequested: function(dx, dy) { scroller.scrollBy(dy * Style.space(60)) }

          Flickable {
            id: scroller
            anchors.fill: parent
            contentWidth: width
            contentHeight: content.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            flickableDirection: Flickable.VerticalFlick
            interactive: contentHeight > height

            function scrollBy(dy) {
              contentY = Math.max(0, Math.min(contentHeight - height, contentY + dy))
            }

            // The chosen card in full view, with as little scrolling as can be.
            function reveal(y, h) {
              if (y < contentY) scrollBy(y - contentY)
              else if (y + h > contentY + height) scrollBy(y + h - contentY - height)
            }

            WheelScroll { flickable: scroller }

            PanelContent {
              id: content
              width: scroller.width
              strings: tr
              activeVerb: root.activeVerb
              serviceState: root.serviceState
              queueStale: root.queueStale
              focusEnabled: root.focusEnabled
              hasPriorWindow: root.hasPriorWindow
              notice: root.notice
              items: root.queueItems
              makeLink: maker
              moreTabs: root.moreTabs
              dismissed: root.dismissed
              onDismissRequested: function(item) { root.setDismissed(Notices.dismiss(root.dismissed, item)) }
              onUndoRequested: root.setDismissed({})
              onShowRequested: function(y, h) { scroller.reveal(y, h) }
              onVerbChosen: function(v) { root.activeVerb = v }
              onRefreshRequested: root.requestSnapshotEverywhere()
              onFocusRequested: function(itemId) { root.go(["show", itemId]) }
              onBackRequested: root.go(["back"])
              onCloseRequested: root.close()
              // Windows that were moved got the keyboard. A panel that yields and
              // comes back asks for it again.
              onKeyboardNeeded: {
                popup.yielding = true
                popup.yielding = false
              }
            }
          }
        }
      }
    }
  }
}
