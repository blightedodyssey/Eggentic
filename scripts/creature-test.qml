// Eggentic skins, test 1: one creature on top of a real window.
//
// Run it in a terminal:   ./scripts/creature-test.sh
// Stop it with Ctrl+C. It also stops by itself after ten minutes.
//
// It installs nothing, saves nothing and changes no setting. It has no code
// that reads the keyboard or the mouse: `mask: Region {}` hands every click to
// whatever is underneath. Omarchy's own dictation effect stands on windows in
// the same way (shell/plugins/dictation/Dictation.qml).
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Wayland

ShellRoot {
  id: root

  // The drawing: k = outline, o = body, w = light, . = nothing.
  readonly property var stand: [
    "..kk......kk....",
    ".kook....kook...",
    ".koookkkkoook...",
    ".koooooooooook..",
    ".kookoooookook..",
    ".kookoooookook..",
    ".kwoooookooowk..",
    ".koooooooooook..",
    "..koooooooook.kk",
    "..koowwwwoookkok",
    "..koowwwwooookok",
    "..koowwwwooookk.",
    "..kookkkkookk...",
    "..kkk....kkk...."
  ]
  readonly property var wave: [
    "..kk......kk.kk.",
    ".kook....kookook",
    ".koookkkkooooook",
    ".kooooooooooook.",
    ".kookoooookook..",
    ".kookoooookook..",
    ".kwoooookooowk..",
    ".koooooooooook..",
    "..koooooooook...",
    "..koowwwwoook...",
    "..koowwwwoook...",
    "..koowwwwoook...",
    "..kookkkkookk...",
    "..kkk....kkk...."
  ]
  readonly property var paint: ({ k: "#2f211c", o: "#f2a07b", w: "#fff3df" })
  // Smaller when the window touches the bar, so that the creature covers as
  // little of the window as it can.
  readonly property int cell: surface.feet >= 56 ? 4 : 3
  // Omarchy's titlebar on floating windows; tiled windows have none.
  readonly property int titlebar: 30

  // The window that had the keyboard last. While a panel or a menu has the
  // keyboard no window does, and the creature stays where it was.
  property string address: ""
  readonly property var active: Hyprland.toplevels.values.find(w => w.wayland && w.wayland === ToplevelManager.activeToplevel) || null
  onActiveChanged: if (active) {
    address = active.address
    greet()
  }

  readonly property var target: Hyprland.toplevels.values.find(w => w.address === address) || null
  readonly property var win: target && target.lastIpcObject && target.lastIpcObject.at ? target.lastIpcObject : null
  readonly property var monitor: win ? Hyprland.monitors.values.find(m => m.id === win.monitor) || null : null
  readonly property var screen: monitor ? Quickshell.screens.find(s => s.name === monitor.name) || null : null
  readonly property var workspace: monitor ? monitor.activeWorkspace : null
  // Full screen covers the creature by itself (layer Top), but one that appears
  // while a window is already full screen would be drawn over it.
  readonly property bool covered: !!workspace && workspace.hasFullscreen
  readonly property bool here: !!screen && !!workspace && !!win.workspace && win.workspace.id === workspace.id && !covered

  property bool waving: false
  property bool talking: false
  function greet() {
    waving = true
    talking = true
    hand.restart()
    quiet.restart()
    look()
  }
  Timer { id: hand; interval: 700; onTriggered: root.waving = false }
  Timer { id: quiet; interval: 6000; onTriggered: root.talking = false }

  // Hyprland tells when windows open, close or change workspace, but not when
  // one is dragged or resized. So: look at every event, look again when the
  // layout has settled, and look now and then in between.
  function look() {
    Hyprland.refreshToplevels()
    settle.restart()
  }
  Connections {
    target: Hyprland
    function onRawEvent(event) {
      if (/^(openwindow|closewindow|movewindowv2|workspacev2|fullscreen|changefloatingmode|focusedmonv2|configreloaded)$/.test(event.name)) root.look()
    }
  }
  Timer { id: settle; interval: 150; onTriggered: Hyprland.refreshToplevels() }
  Timer {
    interval: root.win && root.win.floating ? 200 : 1000
    repeat: true
    running: root.here
    onTriggered: Hyprland.refreshToplevels()
  }

  Component.onCompleted: {
    look()
    console.log("The creature stands on the window you are using. Ctrl+C stops it.")
  }
  Timer { interval: 600000; running: true; onTriggered: Qt.quit() }

  PanelWindow {
    id: surface
    screen: root.screen
    visible: root.here
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    mask: Region {}
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "eggentic-creature-test"

    anchors { top: true; left: true }
    implicitWidth: 290
    implicitHeight: 14 * root.cell
    // The window's top edge, from the top of the screen.
    readonly property real feet: root.here ? root.win.at[1] - (root.win.floating ? root.titlebar : 0) - root.screen.y : 0
    margins {
      left: root.here ? Math.max(0, Math.min(root.screen.width - implicitWidth, root.win.at[0] - root.screen.x + root.win.size[0] * 0.2)) : 0
      top: root.here ? Math.max(0, feet - implicitHeight) : 0
    }

    Item {
      anchors.fill: parent

      Repeater {
        model: {
          var rows = root.waving ? root.wave : root.stand
          var out = []
          for (var y = 0; y < rows.length; y++)
            for (var x = 0; x < rows[y].length; x++)
              if (rows[y][x] !== ".") out.push({ x: x, y: y, c: root.paint[rows[y][x]] })
          return out
        }
        Rectangle {
          required property var modelData
          x: modelData.x * root.cell
          y: modelData.y * root.cell
          width: root.cell
          height: root.cell
          color: modelData.c
          antialiasing: false
        }
      }

      Rectangle {
        visible: root.talking
        x: 88
        y: 2
        width: words.implicitWidth + 20
        height: words.implicitHeight + 10
        color: root.paint.w
        border { width: 3; color: root.paint.k }
        antialiasing: false
        Text {
          id: words
          anchors.centerIn: parent
          text: "Click right through me."
          color: root.paint.k
          font { family: "monospace"; pixelSize: 12; bold: true }
        }
      }
      Repeater {
        model: root.talking ? 2 : 0
        Rectangle {
          required property int index
          x: 68 + index * 9
          y: 26 - index * 6
          width: 6
          height: 6
          color: root.paint.w
          border { width: 1; color: root.paint.k }
          antialiasing: false
        }
      }
    }
  }
}
