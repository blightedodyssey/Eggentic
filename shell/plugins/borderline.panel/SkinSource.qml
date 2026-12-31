import QtQuick
import Quickshell
import qs.Commons as Commons
import "Skin.js" as Skin

// The skin that is on, read from the file that `eggentic-theme skin` writes. It
// lives with the open panel, so nothing is watched while the panel is closed.
Item {
  id: root

  readonly property var skin: Skin.parse(file.text)
  readonly property string family: font.status === FontLoader.Ready ? font.name : ""

  visible: false

  Commons.WatchedFile {
    id: file
    path: (Quickshell.env("XDG_STATE_HOME") || ((Quickshell.env("HOME") || "") + "/.local/state")) + "/eggentic/skin/now.json"
  }

  FontLoader {
    id: font
    source: root.skin !== null ? Skin.url(root.skin.font.file) : ""
  }
}
