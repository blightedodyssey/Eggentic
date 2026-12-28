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
  if [[ -f "$SHELL_JSON" ]] && ! grep -q '"eggentic.aether"' "$SHELL_JSON"; then
    omarchy bar put eggentic.aether --after omarchy.agents
  fi
fi

mkdir -p "$UNIT_DIR"
cat > "$UNIT_PATH" <<EOF
[Unit]
Description=Eggentic AETHER read-only local IPC coordinator
After=graphical-session.target

[Service]
Type=simple
ExecStart=$BIN_PATH serve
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
  [[ -S "${XDG_RUNTIME_DIR:-}/aether/aether.sock" ]] && break
  sleep 0.1
done

"$ROOT/scripts/smoke-live-ipc.sh"
echo "DEPLOY_LOCAL_OK"
