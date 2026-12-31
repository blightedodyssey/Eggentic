#!/usr/bin/env bash
# Tries scripts/try-all.sh on a made-up Omarchy home, never on the real one:
#
#   1. Super+Ctrl+M free: install, then put back.
#   2. Super+Ctrl+M taken by the person: install leaves it alone, then put back.
#   3. An install that fails halfway: it puts back by itself.
#   4. Installed by an older try-all (OLD_TRY_ALL, the commit before --update
#      came), updated with --update from this branch, then put back: the first
#      backup is untouched by the update, and the put-back still makes the home
#      as it was before try-all went on.
#
# After each put-back, the made-up home has to be the same as before, byte for
# byte, with the same modes and links (diff -r and a listing of every entry).
# Only the try-all folder with its backups stays, which is expected, and Go's
# own counters in ~/.config/go, which the go command keeps for itself wherever
# it builds (like its caches, which the test keeps outside the home).
#
# Hyprland, systemd and Omarchy are stand-ins in a folder of commands put first
# on the PATH. The panel's service is the real one, built from this branch, and
# the theme command and the egg are built for real too.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REAL_CARGO_HOME="${CARGO_HOME:-$HOME/.cargo}"
REAL_RUSTUP_HOME="${RUSTUP_HOME:-$HOME/.rustup}"
T="$(mktemp -d)"
FAKE="$T/fake"
STUBS="$T/bin"
mkdir -p "$FAKE" "$STUBS" "$T/run" "$T/cache"
chmod 700 "$T/run"

stop_service() {
  if [[ -f "$FAKE/svc.pid" ]]; then
    kill "$(cat "$FAKE/svc.pid")" 2>/dev/null || true
    rm -f "$FAKE/svc.pid"
  fi
}
OLD_TRY_ALL="${OLD_TRY_ALL:-cdd91fc}"
trap 'stop_service; git -C "$ROOT" worktree remove --force "$T/old" >/dev/null 2>&1 || true; rm -rf -- "$T"' EXIT

# ---- stand-ins ----
cat >"$STUBS/hyprctl" <<'EOF'
#!/usr/bin/env bash
# Hyprland 0.57.2, as far as the scripts ask it.
toggles="$HOME/.local/state/omarchy/toggles/hypr"
binds() {
  local extra="[]"
  if [[ -f "$toggles/eggentic-moods.lua" ]]; then
    extra='[{"modmask":68,"submap":"","key":"M","keycode":0,"description":"Eggentic: bring back the last mood","arg":""}]'
  fi
  jq -c --argjson extra "$extra" '. + $extra' "$FAKE/binds.json"
}
case "$*" in
  "-j version") echo '{"version":"0.57.2"}' ;;
  "reload") echo ok ;;
  "--batch reload ; configerrors") echo ok ;;
  "binds -j") binds ;;
  "clients -j") echo '[]' ;;
  *) echo "hyprctl stand-in: unknown '$*'" >&2; exit 1 ;;
esac
EOF

cat >"$STUBS/systemctl" <<'EOF'
#!/usr/bin/env bash
# systemctl --user for one unit. Starting it runs the real service in the
# background, with the made-up home's runtime folder.
[[ "$1" == "--user" ]] && shift
unitdir="$HOME/.config/systemd/user"
alive() { [[ -f "$FAKE/svc.pid" ]] && kill -0 "$(cat "$FAKE/svc.pid")" 2>/dev/null; }
start() {
  alive && return 0
  local exec
  exec="$(sed -n 's/^ExecStart="\([^"]*\)".*/\1/p' "$unitdir/$1")"
  [[ -x "$exec" ]] || { echo "systemctl stand-in: $1 has no program" >&2; return 1; }
  nohup "$exec" serve >>"$FAKE/svc.log" 2>&1 &
  echo $! >"$FAKE/svc.pid"
}
stop() {
  if alive; then kill "$(cat "$FAKE/svc.pid")"; fi
  rm -f "$FAKE/svc.pid"
}
case "$1" in
  show) alive && cat "$FAKE/svc.pid" || echo 0 ;;
  daemon-reload) ;;
  enable)
    shift; [[ "$1" == "--now" ]] && { now=1; shift; }
    mkdir -p "$unitdir/default.target.wants"
    ln -sfn "../$1" "$unitdir/default.target.wants/$1"
    [[ -z "${now:-}" ]] || start "$1" ;;
  start) start "$2" ;;
  restart) stop; sleep 0.2; start "$2" ;;
  stop) stop ;;
  is-active) shift; [[ "$1" == "--quiet" ]] && shift; alive ;;
  *) echo "systemctl stand-in: unknown '$*'" >&2; exit 1 ;;
esac
EOF

cat >"$STUBS/omarchy" <<'EOF'
#!/usr/bin/env bash
# Omarchy 4.0's command, for what the install asks.
json="$HOME/.config/omarchy/shell.json"
case "$1 $2" in
  "plugin validate") echo "valid" ;;
  "restart shell") [[ ! -f "$FAKE/fail-restart" ]] || { echo "the shell didn't restart" >&2; exit 1; } ;;
  "bar put")
    if ! jq -e --arg p "$3" '.bar.right | index($p)' "$json" >/dev/null; then
      tmp="$(mktemp "$json.XXXX")"
      jq --arg p "$3" '.bar.right += [$p]' "$json" >"$tmp" && mv "$tmp" "$json"
    fi
    echo "$3 is on the bar" ;;
  *) echo "omarchy stand-in: unknown '$*'" >&2; exit 1 ;;
esac
EOF

cat >"$STUBS/omarchy-hyprland-corners" <<'EOF'
#!/usr/bin/env bash
# Keeps the corners in a file of Omarchy's settings.
f="$HOME/.config/omarchy/corners"
if [[ $# -eq 0 ]]; then cat "$f" 2>/dev/null || echo theme; else echo "$1" >"$f"; fi
EOF

cat >"$STUBS/omarchy-theme-set" <<'EOF'
#!/usr/bin/env bash
echo "$1" >"$HOME/.local/state/omarchy/current/theme.name"
EOF

printf '#!/usr/bin/env bash\necho "JetBrainsMono Nerd Font"\n' >"$STUBS/fc-match"
printf '#!/usr/bin/env bash\nexit 0\n' >"$STUBS/journalctl"
chmod +x "$STUBS"/*

# ---- a made-up Omarchy home ----
make_home() {
  local h="$1"
  mkdir -p "$h/.config/omarchy/themes/ember-dusk/backgrounds" "$h/.config/omarchy/hooks" \
    "$h/.config/hypr" "$h/.config/systemd/user/default.target.wants" \
    "$h/.local/state/omarchy/current" "$h/.local/state/omarchy/toggles/hypr" \
    "$h/.local/bin" "$h/.local/share/omarchy/themes/tokyo-night" "$h/dotfiles/hypr"
  cat >"$h/.config/omarchy/shell.json" <<'EOF'
{
  "bar": { "left": ["omarchy.menu", "omarchy.workspaces"], "right": ["omarchy.agents", "borderline.panel", "omarchy.clock"] },
  "plugins": ["borderline.panel"]
}
EOF
  printf '[text]\nsize = 11\n' >"$h/.config/omarchy/shell.toml"
  printf 'accent = "#e0af68"\nbackground = "#1a1b26"\nforeground = "#a9b1d6"\n' >"$h/.config/omarchy/themes/ember-dusk/colors.toml"
  head -c 4096 /dev/urandom >"$h/.config/omarchy/themes/ember-dusk/backgrounds/1.png"
  printf 'accent = "#7aa2f7"\n' >"$h/.local/share/omarchy/themes/tokyo-night/colors.toml"
  ln -s ../../../.local/share/omarchy/themes/tokyo-night "$h/.config/omarchy/themes/tokyo-night"
  # Hyprland's settings live in a dotfiles folder, linked in.
  cat >"$h/dotfiles/hypr/hyprland.lua" <<'EOF'
require("default.hypr.defaults")
require("bindings")
require("default.hypr.toggles")
EOF
  printf 'o.bind("SUPER + RETURN", "Terminal", "uwsm-app -- xdg-terminal-exec")\n' >"$h/dotfiles/hypr/bindings.lua"
  rmdir "$h/.config/hypr"
  ln -s ../dotfiles/hypr "$h/.config/hypr"
  echo "ember-dusk" >"$h/.local/state/omarchy/current/theme.name"
  echo "-- the person's own toggle" >"$h/.local/state/omarchy/toggles/hypr/gaps.lua"
  echo "theme" >"$h/.config/omarchy/corners"
  # An older panel, as installed on the host.
  printf '#!/bin/sh\nexec sleep 600\n' >"$h/.local/bin/borderline-panel"
  chmod 755 "$h/.local/bin/borderline-panel"
  printf '[Unit]\nDescription=old\n[Service]\nExecStart="%s" serve\n' "$h/.local/bin/borderline-panel" >"$h/.config/systemd/user/borderline-panel.service"
  ln -s ../borderline-panel.service "$h/.config/systemd/user/default.target.wants/borderline-panel.service"
  printf '[Unit]\nDescription=something of the person\n' >"$h/.config/systemd/user/other.service"
  chmod 600 "$h/.config/omarchy/shell.toml"
}

# Every entry with its type, mode, size and link, then its content.
listing() { (cd "$1" && find . \( -path ./.local/share/eggentic-try-all -o -path ./.config/go \) -prune -o -printf '%y %m %s %l %p\n' | sort -k5); }

same_as_before() {
  local label="$1"
  diff -r --no-dereference -x eggentic-try-all -x go "$T/before/" "$HOME/" >"$T/$label.diff" 2>&1 &&
    diff <(listing "$T/before") <(listing "$HOME") >>"$T/$label.diff" 2>&1
  local code=$?
  if ((code == 0)); then
    echo "  $label: the made-up home is the same as before, byte for byte ($(listing "$HOME" | wc -l) entries)"
  else
    echo "  $label: DIFFERENT"
    cat "$T/$label.diff"
    exit 1
  fi
}

run_case() {
  local label="$1" binds="$2"
  echo "== $label"
  stop_service
  rm -rf -- "$T/home" "$T/before" "$T/run/borderline" "$T/run/eggentic"
  rm -f "$FAKE/fail-restart"
  mkdir -p "$T/home"
  export HOME="$T/home"
  make_home "$HOME"
  echo "$binds" >"$FAKE/binds.json"
  # The old service runs, as it does on the host.
  systemctl --user start borderline-panel.service
  cp -a "$HOME" "$T/before"
}

export FAKE PATH="$STUBS:$PATH" XDG_RUNTIME_DIR="$T/run"
export CARGO_HOME="$REAL_CARGO_HOME" RUSTUP_HOME="$REAL_RUSTUP_HOME"
export GOCACHE="$T/cache/go" GOMODCACHE="$T/cache/gomod" GOPATH="$T/cache/gopath"
unset XDG_CONFIG_HOME XDG_STATE_HOME

FREE='[{"modmask":64,"submap":"","key":"RETURN","keycode":0,"description":"Terminal","arg":""}]'
TAKEN='[{"modmask":64,"submap":"","key":"RETURN","keycode":0,"description":"Terminal","arg":""},{"modmask":68,"submap":"","key":"M","keycode":0,"description":"Mute the microphone","arg":""}]'

# 1. Free key.
run_case "1 free key" "$FREE"
"$ROOT/scripts/try-all.sh" | tee "$T/install-1.log"
grep -q TRY_ALL_OK "$T/install-1.log"
test -f "$HOME/.local/state/omarchy/toggles/hypr/eggentic-moods.lua"
test -x "$HOME/.local/bin/eggentic-theme" && test -x "$HOME/.local/bin/eggentic-egg"
grep -q 'family = "JetBrainsMono Nerd Font"' "$HOME/.config/omarchy/shell.toml"
grep -q sharp "$HOME/.config/omarchy/corners"
test -f "$HOME/.config/omarchy/plugins/borderline.panel/NoticeCard.qml"
test -f "$HOME/.config/omarchy/plugins/borderline.panel/Hatchling.qml"
echo "  installed: theme command, egg, panel with the keyboard cards and the hatchling, square corners, one font, Super+Ctrl+M"
changed="$(diff -rq --no-dereference -x eggentic-try-all -x go "$T/before/" "$HOME/" | wc -l || true)"
((changed > 0)) || { echo "  the install changed nothing"; exit 1; }
echo "  the install changed $changed files and folders in the made-up home"
grep -qx "$HOME/dotfiles/hypr" "$HOME/.local/share/eggentic-try-all/installed/places"
echo "  the dotfiles folder behind ~/.config/hypr was saved too"
# Before the put-back, a change made through the link and a mood that set
# another theme. Both have to go back as well.
echo 'o.bind("SUPER + X", "x", "x")' >>"$HOME/.config/hypr/bindings.lua"
omarchy-theme-set eggentic-mood
"$HOME/.local/share/eggentic-try-all/try-all.sh" --back | tee "$T/back-1.log"
grep -q PUT_BACK_OK "$T/back-1.log"
systemctl --user is-active --quiet borderline-panel.service && echo "  the old service runs again"
same_as_before "case 1"

# 2. The key is taken.
run_case "2 key taken" "$TAKEN"
"$ROOT/scripts/try-all.sh" | tee "$T/install-2.log"
grep -q "Super+Ctrl+M is already used (Mute the microphone), so it is left alone" "$T/install-2.log"
test ! -e "$HOME/.local/state/omarchy/toggles/hypr/eggentic-moods.lua"
echo "  Super+Ctrl+M was left alone"
"$HOME/.local/share/eggentic-try-all/try-all.sh" --back | tee "$T/back-2.log"
grep -q PUT_BACK_OK "$T/back-2.log"
same_as_before "case 2"

# 3. The shell doesn't restart, so deploy-local.sh fails halfway.
run_case "3 install fails halfway" "$FREE"
touch "$FAKE/fail-restart"
if "$ROOT/scripts/try-all.sh" >"$T/install-3.log" 2>&1; then
  echo "  the install should have failed"; exit 1
fi
tail -n 3 "$T/install-3.log"
grep -q PUT_BACK_OK "$T/install-3.log"
test ! -e "$HOME/.local/share/eggentic-try-all/installed"
same_as_before "case 3"

# 4. Installed by an older try-all, then updated.
run_case "4 update keeps the first backup" "$FREE"
git -C "$ROOT" worktree add -q --detach "$T/old" "$OLD_TRY_ALL"
"$T/old/scripts/try-all.sh" | tee "$T/install-4.log"
grep -q TRY_ALL_OK "$T/install-4.log"
DATA="$HOME/.local/share/eggentic-try-all"
FIRST="$(readlink -f "$DATA/installed")"
sums() { (cd "$1" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum); }
sums "$FIRST" >"$T/backup-before-update"
# The theme that is on is one of Omarchy quattro's, whose colours have names.
mkdir -p "$HOME/.local/state/omarchy/current/theme"
cp "$ROOT/theme/tests/fixtures/omarchy/quattro/tokyo-night/colors.toml" "$HOME/.local/state/omarchy/current/theme/colors.toml"
echo tokyo-night >"$HOME/.local/state/omarchy/current/theme.name"
VALUES="$ROOT/theme/tests/fixtures/moods/confident-contrastable.json"
if "$HOME/.local/bin/eggentic-theme" mood --values "$VALUES" --dry-run >"$T/mood-old.log" 2>&1; then
  echo "  the older mood command should have stopped on quattro's names"; exit 1
fi
grep -q "colors.toml has no color0" "$T/mood-old.log"
echo "  before the update: $(tail -n 1 "$T/mood-old.log")"
"$ROOT/scripts/try-all.sh" --update | tee "$T/update-4.log"
grep -q TRY_ALL_UPDATE_OK "$T/update-4.log"
test "$(readlink -f "$DATA/installed")" == "$FIRST"
test "$(find "$DATA/backups" -mindepth 1 -maxdepth 1 | wc -l)" -eq 1
sums "$FIRST" | cmp -s - "$T/backup-before-update" || { echo "  the update changed the first backup"; exit 1; }
echo "  the first backup is untouched ($(wc -l <"$T/backup-before-update") files the same), and no other was made"
cmp -s "$ROOT/theme/target/release/eggentic-theme" "$HOME/.local/bin/eggentic-theme"
cmp -s "$ROOT/scripts/try-all.sh" "$DATA/try-all.sh"
"$HOME/.local/bin/eggentic-theme" mood --values "$VALUES" --dry-run >"$T/mood-new.log"
grep -q "nothing was changed" "$T/mood-new.log"
echo "  after the update: $(grep -m1 'readability' "$T/mood-new.log")"
"$DATA/try-all.sh" --back | tee "$T/back-4.log"
grep -q PUT_BACK_OK "$T/back-4.log"
same_as_before "case 4"

echo "TRY_ALL_FAKE_HOME_OK"
