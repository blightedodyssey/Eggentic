import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Services.UPower
import Quickshell.Wayland
import qs.Commons
import "Skin.js" as Skin
import "Stand.js" as Stand

// The creatures while a skin is on: who they are, and the window they stand on.
Item {
  id: root

  required property var skin
  property string family: ""

  readonly property var all: Stand.cast(agents.items, agents.lost, Skin.stateOf)
  readonly property bool wanted: all.length > 0
  readonly property var crew: Stand.crew(all, spot !== null ? spot.slots : 0)

  // As text, so that nothing is drawn again while the window stays put.
  readonly property string spotText: JSON.stringify(wanted ? Stand.place(
    Hyprland.toplevels.values.map(w => w.lastIpcObject),
    Hyprland.monitors.values.map(m => m.lastIpcObject), all.length) : null)
  readonly property var spot: JSON.parse(spotText)
  readonly property var screen: spot !== null ? Quickshell.screens.find(s => s.name === spot.screen) || null : null

  // ── Who speaks ────────────────────────────────────────────────────────────
  property var before: ({})
  property var speaking: null

  function hear() {
    var next = quiet.running ? null : Stand.speaker(before, crew.shown, speaking)
    before = Stand.states(before, all)
    if (next !== null) {
      speaking = next
      speech.restart()
    } else if (speaking !== null && before[speaking.key] !== speaking.state) {
      speaking = null
    }
  }

  // Nobody speaks right after a login.
  Timer { id: quiet; interval: 10000; running: true }
  Timer { id: speech; interval: 6000; onTriggered: root.speaking = null }

  Agents {
    id: agents
    onTold: root.hear()
    onLostChanged: if (lost) root.speaking = null
  }

  // ── Where the windows are ─────────────────────────────────────────────────
  // Hyprland tells when windows come, go or change workspace, but not when one
  // is dragged or resized. So: look at every event, look again when the layout
  // has settled, and now and then in between. Never while there is nobody to
  // place.
  function look() {
    if (!settle.running) refresh()
    settle.restart()
  }
  function refresh() {
    Hyprland.refreshMonitors()
    Hyprland.refreshToplevels()
  }

  onWantedChanged: if (wanted) look()

  Connections {
    target: Hyprland
    enabled: root.wanted
    function onRawEvent(event) {
      if (/^(openwindow|closewindow|movewindowv2|activewindowv2|workspacev2|activespecial|fullscreen|changefloatingmode|pin|togglegroup|moveintogroup|moveoutofgroup|focusedmonv2|monitoraddedv2|monitorremovedv2|openlayer|closelayer|configreloaded)$/.test(event.name)) root.look()
    }
  }
  Timer { id: settle; interval: 150; onTriggered: root.refresh() }
  Timer {
    interval: root.spot !== null && root.spot.floating ? 200 : 1000
    repeat: true
    running: root.spot !== null && !root.spot.floor
    onTriggered: Hyprland.refreshToplevels()
  }

  PanelWindow {
    screen: root.screen
    visible: root.screen !== null && root.crew.shown.length > 0
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    // Every click goes through to what is below.
    mask: Region {}
    WlrLayershell.layer: root.spot !== null && root.spot.floor ? WlrLayer.Bottom : WlrLayer.Top
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "eggentic-creatures"

    anchors { top: true; left: true }
    implicitWidth: root.spot !== null ? root.spot.width : 1
    implicitHeight: root.spot !== null ? root.spot.height : 1
    margins {
      left: root.spot !== null ? root.spot.x : 0
      top: root.spot !== null ? root.spot.y : 0
    }

    CreatureRow {
      anchors.fill: parent
      skin: root.skin
      family: root.family
      scaling: root.spot !== null ? root.spot.scale : 1
      shown: root.crew.shown
      more: root.crew.more
      speaking: root.speaking
      moving: !UPower.onBattery && !Style.reduceMotion
    }
  }
}
