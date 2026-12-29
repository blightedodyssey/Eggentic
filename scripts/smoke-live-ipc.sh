#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME_DIR="${XDG_RUNTIME_DIR:-}"
if [[ -z "$RUNTIME_DIR" ]]; then
  echo "FAIL: XDG_RUNTIME_DIR is unset" >&2
  exit 1
fi

SOCK_DIR="$RUNTIME_DIR/borderline"
SOCK_PATH="$SOCK_DIR/borderline.sock"

DIR_MODE=$(stat -c '%a' "$SOCK_DIR")
SOCK_MODE=$(stat -c '%a' "$SOCK_PATH")
if [[ "$DIR_MODE" != "700" || "$SOCK_MODE" != "600" ]]; then
  echo "FAIL: expected 700/600 on $SOCK_DIR / $SOCK_PATH, got $DIR_MODE / $SOCK_MODE" >&2
  exit 1
fi

CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
MODEL_JS="$CONFIG_HOME/omarchy/plugins/borderline.panel/Model.js"
if [[ ! -f "$MODEL_JS" ]]; then
  MODEL_JS="$ROOT/shell/plugins/borderline.panel/Model.js"
fi

node -e '
const net = require("net");
const assert = require("assert/strict");
const Model = require(process.argv[1]);
const sockPath = process.argv[2];

const c = net.createConnection(sockPath);
setTimeout(() => {
  console.error("FAIL: IPC handshake timed out");
  process.exit(1);
}, 3000).unref();

let buf = "";
const frames = [];
// It asks what the plugin asks, in the same order.
c.on("connect", () => c.write(Model.buildClientFrame("hello")));
c.on("data", (d) => {
  buf += d.toString("utf8");
  let idx;
  while ((idx = buf.indexOf("\n")) !== -1) {
    frames.push(Model.parseIpcFrame(buf.slice(0, idx)));
    buf = buf.slice(idx + 1);
    if (frames.length === 1 && frames[0].ok) c.write(Model.buildClientFrame("watch"));
    if (frames.length === 2) {
      c.end();
      assert.equal(frames[0].ok, true);
      assert.equal(frames[0].kind, "hello_ack");
      assert.equal(frames[0].readOnly, true);
      assert.equal(frames[1].ok, true);
      assert.equal(frames[1].kind, "queue_snapshot");
      console.log("LIVE_IPC_OK:", JSON.stringify({ protocol: frames[0].protocol, items: frames[1].items.length, stale: frames[1].stale }));
    }
  }
});
c.on("close", () => {
  if (frames.length < 2) {
    console.error("FAIL: the service hung up on the plugin:", frames[0]?.error ?? "no answer");
    process.exit(1);
  }
});
c.on("error", (err) => {
  console.error("FAIL:", err.message, "(do the service and the plugin come from the same version?)");
  process.exit(1);
});
' "$MODEL_JS" "$SOCK_PATH"

if command -v journalctl >/dev/null 2>&1; then
  # Omarchy logs the shell under a tag, not a unit, and Quickshell puts the
  # level ahead of the file name.
  SHELL_LOG="$(journalctl --user -t omarchy-shell --since "${SMOKE_LOG_SINCE:-30 seconds ago}" --no-pager 2>/dev/null || true)"
  FAULTS="$("$ROOT/scripts/shell-log-faults.sh" <<<"$SHELL_LOG")"
  if [[ -n "$FAULTS" ]]; then
    echo "$FAULTS"
    echo "FAIL: omarchy-shell logged borderline.panel warnings/errors" >&2
    exit 1
  fi
fi

echo "SMOKE_LIVE_IPC_PASS"
