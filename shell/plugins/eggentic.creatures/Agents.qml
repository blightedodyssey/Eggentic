import QtQuick
import Quickshell
import Quickshell.Io
import "Model.js" as Model

// What the agents do, from the read-only socket that the panel reads too.
Item {
  id: root

  property var items: []
  // The service is gone or behind, so nobody knows what the agents do now.
  property bool lost: true
  property int tries: 0

  signal told()

  readonly property string place: {
    var dir = Quickshell.env("XDG_RUNTIME_DIR") || ""
    return dir !== "" ? dir + "/borderline/borderline.sock" : ""
  }

  Component.onCompleted: if (place !== "") socket.connected = true

  Socket {
    id: socket
    path: root.place
    connected: false

    function send(kind) {
      write(Model.buildClientFrame(kind))
      flush()
    }

    onConnectedChanged: {
      if (connected) send("hello")
      else root.lost = true
    }
    // Never disconnect in here. Quickshell 0.3 drops the socket itself right
    // after this handler, and takes the whole shell down if it is already gone.
    onError: root.lost = true

    parser: SplitParser {
      splitMarker: "\n"
      onRead: function(line) {
        if (!socket.connected) return
        var frame = Model.parseIpcFrame(String(line))
        if (frame.ok && frame.kind === "hello_ack") socket.send("watch")
        else if (frame.ok && frame.kind === "queue_snapshot") {
          root.items = frame.items
          root.lost = frame.stale
          root.tries = 0
          root.told()
        } else {
          console.warn("eggentic.creatures: the service said " + frame.error)
          socket.connected = false
        }
      }
    }
  }

  // The service can start after the shell, or start again. Later on it is asked
  // less often.
  Timer {
    interval: root.tries < 6 ? 5000 : 60000
    repeat: true
    running: root.place !== "" && !socket.connected
    onTriggered: {
      root.tries++
      socket.connected = true
    }
  }
}
