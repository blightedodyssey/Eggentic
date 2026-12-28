#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
BIN_DIR="$HOME/.local/bin"
BIN_PATH="$BIN_DIR/eggentic-aether"
PLUGIN_SRC="$ROOT/shell/plugins/eggentic.aether"
PLUGIN_DST="$CONFIG_HOME/omarchy/plugins/eggentic.aether"
SHELL_JSON="$CONFIG_HOME/omarchy/shell.json"
SHELL_BAK="$CONFIG_HOME/omarchy/shell.json.bak.eggentic"
UNIT_DIR="$CONFIG_HOME/systemd/user"
UNIT_PATH="$UNIT_DIR/eggentic-aether.service"

# A copy started by hand would keep the socket, and the new service would never
# get it.
UNIT_PID="$(systemctl --user show -p MainPID --value eggentic-aether.service)"
OTHER_PIDS="$(pgrep -u "$UID" -f '^[^ ]*aether serve( |$)' | grep -vx "${UNIT_PID:-0}" | paste -sd ' ' || true)"
if [[ -n "$OTHER_PIDS" ]]; then
  echo "FAIL: another copy of the service is running (process $OTHER_PIDS). Stop it, then run this again. Nothing was changed." >&2
  exit 1
fi

mkdir -p "$ROOT/build"
go -C "$ROOT" build -o "$ROOT/build/eggentic-aether" ./cmd/aether

# Install as eggentic-aether so /usr/bin/aether is never shadowed.
install -Dm755 "$ROOT/build/eggentic-aether" "$BIN_PATH"
cmp -s "$ROOT/build/eggentic-aether" "$BIN_PATH"
rm -f "$ROOT/build/eggentic-aether"

if [[ -f "$SHELL_JSON" && ! -f "$SHELL_BAK" ]]; then
  cp -p "$SHELL_JSON" "$SHELL_BAK"
  cmp -s "$SHELL_JSON" "$SHELL_BAK"
fi

mkdir -p "$PLUGIN_DST"
cp -a "$PLUGIN_SRC/." "$PLUGIN_DST/"

if command -v omarchy >/dev/null 2>&1; then
  omarchy plugin validate "$PLUGIN_DST"
fi

mkdir -p "$UNIT_DIR"
cat > "$UNIT_PATH" <<EOF
[Unit]
Description=Border-line: tells the bar what the agents do, and arranges windows when its panel asks
After=graphical-session.target

[Service]
Type=simple
ExecStart="$BIN_PATH" serve
Restart=on-failure
RestartSec=2
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=default.target
EOF

systemctl --user daemon-reload
systemctl --user enable --now eggentic-aether.service
systemctl --user restart eggentic-aether.service

# Wait briefly for socket creation, then run live smoke verification.
for _ in $(seq 1 20); do
  [[ -S "${XDG_RUNTIME_DIR:-}/borderline/borderline.sock" ]] && break
  sleep 0.1
done

# A running omarchy-shell can keep the plugin code it loaded first even after it
# notices the changed files, so only a restart surely shows the new panel.
SMOKE_LOG_SINCE="$(date '+%F %T')"
if command -v omarchy >/dev/null 2>&1 && ! omarchy restart shell; then
  echo "FAIL: everything is installed, but restarting the Omarchy shell failed (reason above), so the bar may still show the old panel. If the session is locked, unlock it, then run this again." >&2
  exit 1
fi

# Only the restarted shell surely knows a plugin that was not there before. A
# widget that is already on the bar stays where it is. shell.json doesn't tell
# whether it is, because a theme can bring a bar of its own.
if command -v omarchy >/dev/null 2>&1; then
  put="$(omarchy bar put eggentic.aether --after omarchy.agents 2>&1)" || true
  echo "$put"
  # It can give up without an error.
  if [[ "$put" != *"is on the bar"* ]]; then
    echo "FAIL: everything is installed, but Omarchy did not put the panel on the bar (reason above). Run this again." >&2
    exit 1
  fi
fi

# The restart returns before the plugin has loaded, and a service that can't
# start still looks active for a moment.
sleep 3
if ! systemctl --user is-active --quiet eggentic-aether.service; then
  echo "FAIL: eggentic-aether.service is not running. Its log says why: journalctl --user -u eggentic-aether.service" >&2
  exit 1
fi

SMOKE_LOG_SINCE="$SMOKE_LOG_SINCE" "$ROOT/scripts/smoke-live-ipc.sh"
echo "DEPLOY_LOCAL_OK"
