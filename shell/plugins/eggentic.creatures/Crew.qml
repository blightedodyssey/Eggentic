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

  readonly property var all: Stand.cast(agents.items, agents.lost, Skin.stateOf, Skin.number)
  readonly property bool wanted: all.length > 0
  readonly property var crew: Stand.crew(all, spot !== null ? spot.slots : 0)

  // As text, so that nothing is drawn again while the window stays put.
  readonly property string spotText: JSON.stringify(wanted ? Stand.place(
    Hyprland.toplevels.values.map(w => root.named(w.lastIpcObject)),
    Hyprland.monitors.values.map(m => m.lastIpcObject), all.length) : null)
  readonly property var spot: JSON.parse(spotText)
  readonly property var screen: spot !== null ? Quickshell.screens.find(s => s.name === spot.screen) || null : null

  // The title strip has the name of the window's app. For an app that Omarchy
  // doesn't know it has the window's whole title, and that can be long.
  function named(w) {
    return w && w.class && w.title && !DesktopEntries.heuristicLookup(w.class) ? Object.assign({ words: w.title.length }, w) : w
  }

  // ── Who speaks ────────────────────────────────────────────────────────────
  property var before: ({})
  property var speaking: null

  function hear() {
    var next = quiet.running ? null : Stand.speaker(before, crew.shown, speaking)
    before = Stand.states(before, all)
    if (next !== null) {
      speaking = next
      speech.restart()
    } else if (speaking !== null && !all.some(c => c.key === speaking.key && c.state === speaking.state)) {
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
  property bool again: false
  property string active: ""
  function look() {
    if (settle.running) again = true
    else {
      refresh()
      settle.start()
    }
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
      // It also comes when the window in use only changes its title.
      if (event.name === "activewindowv2") {
        if (event.data === root.active) return
        root.active = event.data
      }
      if (/^(openwindow|closewindow|movewindowv2|activewindowv2|workspacev2|activespecial|fullscreen|changefloatingmode|pin|togglegroup|moveintogroup|moveoutofgroup|focusedmonv2|monitoraddedv2|monitorremovedv2|openlayer|closelayer|configreloaded)$/.test(event.name)) root.look()
    }
  }
  Timer {
    id: settle
    interval: 150
    onTriggered: {
      root.refresh()
      if (root.again) start()
      root.again = false
    }
  }
  // The bar can come back without an event, so the monitors are asked too.
  Timer {
    interval: 1000
    repeat: true
    running: root.spot !== null && !root.spot.floor
    onTriggered: Hyprland.refreshMonitors()
  }
  Timer {
    interval: root.spot !== null && root.spot.floating ? 200 : 1000
    repeat: true
    running: root.spot !== null && !root.spot.floor
    onTriggered: Hyprland.refreshToplevels()
  }

  // Two surfaces, and each keeps its layer. Hyprland misses a change of the
  // layer that comes before a surface is on the screen, and then the creatures
  // would stand behind the window for good.
  component Ground: PanelWindow {
    id: ground
    required property var crowd
    required property bool floor
    readonly property var spot: crowd.spot !== null && crowd.spot.floor === floor ? crowd.spot : null

    screen: crowd.screen
    visible: spot !== null && crowd.screen !== null && crowd.crew.shown.length > 0
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    // Every click goes through to what is below.
    mask: Region {}
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "eggentic-creatures"

    anchors { top: true; left: true }
    implicitWidth: spot !== null ? spot.width : 1
    implicitHeight: spot !== null ? spot.height : 1
    margins {
      left: ground.spot !== null ? ground.spot.x : 0
      top: ground.spot !== null ? ground.spot.y : 0
    }

    CreatureRow {
      anchors.fill: parent
      skin: ground.crowd.skin
      family: ground.crowd.family
      scaling: ground.spot !== null ? ground.spot.scale : 1
      shown: ground.spot !== null ? ground.crowd.crew.shown : []
      more: ground.crowd.crew.more
      speaking: ground.crowd.speaking
      place: ground.spot !== null ? [ground.spot.screen, ground.spot.x, ground.spot.y].join(" ") : ""
      moving: ground.visible && !UPower.onBattery && !Style.reduceMotion
    }
  }

  Ground {
    crowd: root
    floor: false
    WlrLayershell.layer: WlrLayer.Top
  }
  Ground {
    crowd: root
    floor: true
    WlrLayershell.layer: WlrLayer.Bottom
  }
}
