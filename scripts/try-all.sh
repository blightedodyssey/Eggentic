#!/usr/bin/env bash
# Puts everything on the try-all branch on this computer, and takes it all away
# again:
#
#   ./scripts/try-all.sh            saves what is there now, then installs
#   ~/.local/share/eggentic-try-all/try-all.sh --back
#                                   puts back exactly what was saved
#   ./scripts/try-all.sh --back DIR puts back one backup by its folder
#   ./scripts/try-all.sh --update   puts this branch's newer code over what is
#                                   installed, and keeps the first backup
#
# What is installed: the wallpaper theme command `eggentic-theme` (with its
# moods), the panel and its service (scripts/deploy-local.sh, which brings the
# keyboard panel and the egg), the square look with one coding font
# (scripts/look.sh), and Super+Ctrl+M for the last mood (scripts/fit-moods.sh)
# when nothing else has that key. If Super+Ctrl+M is taken, it is left alone.
#
# What is saved first, in ~/.local/share/eggentic-try-all/backups/TIME/: the
# theme, the bar, the hotkeys and the settings, as whole folders:
# ~/.config/omarchy, ~/.config/hypr, ~/.config/systemd/user,
# ~/.local/state/omarchy, ~/.local/state/eggentic and the three commands in
# ~/.local/bin that this installs. Where one of them is a link, what it points
# to is saved too. Omarchy's own files in ~/.local/share/omarchy are not saved,
# because nothing here changes them.
#
# The put-back makes these folders the same as in the backup, byte for byte,
# and checks that they are. What changed in them since the install goes too, so
# first it saves them as they are then, in before-put-back.tar in the same
# backup folder. If the install fails halfway, it puts back by itself.
#
# The update builds and installs the same things again from this folder, and
# leaves the backup alone: the put-back still brings back how it was before
# try-all first went on. It checks that every file of the backup is the same
# afterwards, and writes what it did to updates.log in the try-all folder.
#
# Nothing here runs in the background.
set -euo pipefail

SELF="$(readlink -f "${BASH_SOURCE[0]}")"
ROOT="$(cd "$(dirname "$SELF")/.." && pwd)"
[[ -n "${HOME:-}" && "$HOME" == /* && "$HOME" != "/" ]] || { echo "FAIL: HOME is not set to a folder. Nothing was changed." >&2; exit 1; }
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"
BIN_DIR="$HOME/.local/bin"
DATA="$HOME/.local/share/eggentic-try-all"
POINTER="$DATA/installed"
TOOL="$DATA/tool"
MOODS_FILE="$STATE_HOME/omarchy/toggles/hypr/eggentic-moods.lua"
LOOK_STATE="$STATE_HOME/eggentic/look.state"
UNIT=borderline-panel.service

# The saved places. Each is a folder or a file, and each lies inside HOME.
ROOTS=(
  "$CONFIG_HOME/omarchy"
  "$CONFIG_HOME/hypr"
  "$CONFIG_HOME/systemd/user"
  "$STATE_HOME/omarchy"
  "$STATE_HOME/eggentic"
  "$BIN_DIR/borderline-panel"
  "$BIN_DIR/eggentic-egg"
  "$BIN_DIR/eggentic-theme"
)

say() { echo "try-all: $*"; }
fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# A place that rm -rf may take: inside HOME, never HOME itself.
safe_place() {
  local p="$1"
  [[ -n "$p" && "$p" == "$HOME"/* && "$p" != *"/../"* && "$p" != *"/.." ]] || fail "refusing to touch '$p', which is not inside $HOME"
}

# What links in the saved places point to, outside all of them, inside HOME
# and outside Omarchy's own files. Those are saved too, so that a change made
# through a link (to a dotfiles folder, say) comes back as well.
link_targets() {
  local root link target r inside
  for root in "${ROOTS[@]}"; do
    [[ -e "$root" || -L "$root" ]] || continue
    while IFS= read -r -d '' link; do
      target="$(readlink -e -- "$link" 2>/dev/null)" || continue
      [[ "$target" == "$HOME"/* && "$target" != "$HOME/.local/share/omarchy"* && "$target" != "$DATA"* ]] || continue
      inside=""
      for r in "${ROOTS[@]}"; do
        [[ "$target" == "$r" || "$target" == "$r"/* ]] && inside=1
      done
      [[ -n "$inside" ]] || printf '%s\n' "$target"
    done < <(find "$root" -type l -print0 2>/dev/null)
  done | sort -u
}

# One line for every file, folder and link in the given places: type, mode,
# size, link target and content hash. Times are left out: they say when, not
# what. With a BASE other than "", the places are looked for under BASE, and
# named without it.
snapshot() {
  local base="$1" p
  shift
  for p in "$@"; do
    if [[ ! -e "$base$p" && ! -L "$base$p" ]]; then
      printf 'absent\t%s\n' "$p"
      continue
    fi
    # The fields are split by a unit separator: a tab would let an empty link
    # field vanish.
    find "$base$p" -printf '%y\037%m\037%s\037%l\037%p\n' | LC_ALL=C sort -t$'\037' -k5 | while IFS=$'\037' read -r y m s l path; do
      if [[ "$y" == f ]]; then
        printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$y" "$m" "$s" "$l" "$(sha256sum <"$path" | cut -d' ' -f1)" "${path#"$base"}"
      else
        printf '%s\t%s\t-\t%s\t-\t%s\n' "$y" "$m" "$l" "${path#"$base"}"
      fi
    done
  done
}

meta() { sed -n "s/^$1=//p" "$2/meta" | head -n 1; }

theme_name() { cat "$STATE_HOME/omarchy/current/theme.name" 2>/dev/null || true; }

unit_active() { systemctl --user is-active --quiet "$UNIT" 2>/dev/null && echo yes || echo no; }

# What Super+Ctrl+M does now, if anything. Super is 64 and Ctrl 4; M is key 58.
on_the_key() {
  hyprctl binds -j | jq -r '.[]
    | select(.modmask == 68 and (.submap // "") == "")
    | select((.key | ascii_upcase) == "M" or .keycode == 58)
    | (.description // .arg // "something")'
}

# Puts one backup back. Called by --back, and by the install when it fails.
put_back() {
  local dir="$1" places p name
  [[ -f "$dir/meta" && -f "$dir/places" && -f "$dir/before.manifest" ]] || fail "$dir is not a whole backup. Nothing was changed."
  mapfile -t places <"$dir/places"
  for p in "${places[@]}"; do safe_place "$p"; done

  # What is there now is kept, in case something in it was wanted.
  local now=()
  for p in "${places[@]}"; do [[ -e "$p" || -L "$p" ]] && now+=("${p#/}"); done
  rm -f "$dir/before-put-back.tar"
  if ((${#now[@]})); then
    tar -C / --numeric-owner -cpf "$dir/before-put-back.tar" -- "${now[@]}" ||
      fail "couldn't save what is there now in $dir/before-put-back.tar. Nothing was changed."
  fi
  say "what was there before the put-back is in $dir/before-put-back.tar"

  trap '' INT TERM HUP
  set +e
  # The parts that change more than files take themselves away first. The file
  # copy below then makes everything exact.
  if [[ -f "$MOODS_FILE" && "$(meta moods "$dir")" == "ours" && -x "$dir/tool/scripts/fit-moods.sh" ]]; then
    "$dir/tool/scripts/fit-moods.sh" --back >/dev/null 2>&1
  fi
  if [[ -f "$LOOK_STATE" && "$(meta look "$dir")" == "ours" && -x "$dir/tool/scripts/look.sh" ]]; then
    "$dir/tool/scripts/look.sh" --back >/dev/null 2>&1
  fi
  # A mood can have set another theme: the old one goes on again, so that the
  # apps that run now show it too.
  name="$(meta theme "$dir")"
  if [[ -n "$name" && "$(theme_name)" != "$name" ]] && command -v omarchy-theme-set >/dev/null 2>&1; then
    omarchy-theme-set "$name" >/dev/null 2>&1
  fi
  systemctl --user stop "$UNIT" >/dev/null 2>&1

  for p in "${places[@]}"; do
    safe_place "$p"
    rm -rf -- "$p"
  done
  if [[ -f "$dir/saved.tar" ]]; then
    tar -C / --numeric-owner -xpf "$dir/saved.tar"
  fi

  if [[ -f "$dir/new-folders" ]]; then
    while IFS= read -r p; do
      [[ "$p" == "$HOME"/* ]] && rmdir -- "$p" 2>/dev/null
    done <"$dir/new-folders"
  fi

  systemctl --user daemon-reload >/dev/null 2>&1
  [[ "$(meta service "$dir")" != "yes" ]] || systemctl --user start "$UNIT" >/dev/null 2>&1
  hyprctl reload >/dev/null 2>&1
  if command -v omarchy >/dev/null 2>&1; then omarchy restart shell >/dev/null 2>&1; fi
  set -e
  trap - INT TERM HUP

  snapshot "" "${places[@]}" >"$dir/after-put-back.manifest"
  if ! diff -u "$dir/before.manifest" "$dir/after-put-back.manifest" >"$dir/put-back.diff"; then
    echo "FAIL: some files are not as they were. What differs: $dir/put-back.diff" >&2
    return 1
  fi
  rm -f "$dir/put-back.diff"
  [[ "$(readlink -f "$POINTER" 2>/dev/null)" != "$(readlink -f "$dir")" ]] || rm -f "$POINTER"
  say "PUT_BACK_OK: everything saved in $dir is back, byte for byte ($(wc -l <"$dir/before.manifest") entries checked)"
}

case "${1:-}" in
  "") ;;
  --back)
    dir="${2:-}"
    if [[ -z "$dir" ]]; then
      dir="$(readlink -f "$POINTER" 2>/dev/null || true)"
      [[ -n "$dir" ]] || dir="$(ls -1d "$DATA"/backups/*/ 2>/dev/null | tail -n 1)"
    fi
    [[ -n "$dir" && -d "$dir" ]] || fail "there is no backup to put back. Nothing was changed."
    put_back "$(cd "$dir" && pwd)"
    exit $?
    ;;
  --update) UPDATE=1 ;;
  *) fail "I only know --back [DIR] and --update. Nothing was changed." ;;
esac

# Builds and installs the theme command, the panel, its service and the egg
# from this folder.
install_code() {
  say "building the wallpaper theme command"
  cargo build --release --locked --quiet --manifest-path "$ROOT/theme/Cargo.toml"
  install -Dm755 "$ROOT/theme/target/release/eggentic-theme" "$BIN_DIR/eggentic-theme"

  say "installing the panel, its service and the egg"
  "$ROOT/scripts/deploy-local.sh"
}

# Every file of a backup folder with its hash, the put-back's own copy of the
# scripts included.
backup_sums() {
  (cd "$1" && find . -type f ! -name before-put-back.tar ! -name after-put-back.manifest ! -name put-back.diff -print0 | LC_ALL=C sort -z | xargs -0 sha256sum)
}

if [[ -n "${UPDATE:-}" ]]; then
  [[ -f "$ROOT/scripts/deploy-local.sh" && -f "$ROOT/theme/Cargo.toml" ]] || fail "run this from the Eggentic folder on the try-all branch. Nothing was changed."
  BACKUP="$(readlink -f "$POINTER" 2>/dev/null || true)"
  [[ -n "$BACKUP" && -f "$BACKUP/meta" && -f "$BACKUP/places" && -f "$BACKUP/before.manifest" ]] ||
    fail "try-all isn't installed, so there is nothing to update. Install it with ./scripts/try-all.sh. Nothing was changed."
  for c in go cargo node jq hyprctl systemctl sha256sum; do
    command -v "$c" >/dev/null 2>&1 || fail "$c is not installed. Nothing was changed."
  done
  hyprctl -j version >/dev/null 2>&1 || fail "Hyprland doesn't answer. Nothing was changed."
  SUMS_BEFORE="$(backup_sums "$BACKUP")"
  export PATH="$BIN_DIR:$PATH"
  trap 'code=$?; ((code == 0)) || echo "try-all: the update stopped (reason above). The backup is untouched; run the update again, or put everything back with: $DATA/try-all.sh --back" >&2' EXIT
  say "updating what is installed; the backup from before try-all stays as it is ($BACKUP)"
  install_code
  # The put-back of the newest code, for --back from anywhere. The backup keeps
  # its own copy of the scripts as they were at the install.
  rm -rf -- "$TOOL"
  mkdir -p "$TOOL"
  cp -a "$ROOT/scripts" "$ROOT/shell" "$TOOL/"
  cp "$SELF" "$DATA/try-all.sh"
  chmod 755 "$DATA/try-all.sh"
  trap - EXIT
  [[ "$(backup_sums "$BACKUP")" == "$SUMS_BEFORE" ]] || fail "the backup in $BACKUP changed during the update, which should never happen. Don't put back before checking it."
  printf '%s updated to %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)" >>"$DATA/updates.log"
  if [[ "$(theme_name)" == "eggentic-mood" ]]; then
    say "a mood is on; it gets the new files the next time a mood goes on (eggentic-theme mood last)"
  fi
  say "TRY_ALL_UPDATE_OK. The backup is untouched ($(wc -l <"$BACKUP/before.manifest") entries); everything still goes back with: $DATA/try-all.sh --back"
  exit 0
fi

# The install. Everything that can be known beforehand is checked before
# anything changes.
[[ -f "$ROOT/scripts/deploy-local.sh" && -f "$ROOT/theme/Cargo.toml" ]] || fail "run this from the Eggentic folder on the try-all branch. Nothing was changed."
[[ ! -e "$POINTER" ]] || fail "try-all is already installed ($(readlink -f "$POINTER")). Put it back first: $DATA/try-all.sh --back. Nothing was changed."
for c in go cargo node jq hyprctl systemctl tar sha256sum; do
  command -v "$c" >/dev/null 2>&1 || fail "$c is not installed. Nothing was changed."
done
hyprctl -j version >/dev/null 2>&1 || fail "Hyprland doesn't answer. Nothing was changed."
for p in "${ROOTS[@]}"; do safe_place "$p"; done

KEY_TAKEN=""
if [[ -f "$MOODS_FILE" ]]; then
  MOODS="already"
else
  KEY_TAKEN="$(on_the_key)" || fail "couldn't read Hyprland's shortcuts. Nothing was changed."
  if [[ -n "$KEY_TAKEN" ]]; then MOODS="taken"; else MOODS="ours"; fi
fi
if [[ -f "$LOOK_STATE" ]]; then LOOK="already"; else LOOK="ours"; fi

# The backup.
STAMP="$(date -u +%Y%m%d-%H%M%S)"
BACKUP="$DATA/backups/$STAMP"
[[ ! -e "$BACKUP" ]] || fail "$BACKUP is already there. Try again in a second. Nothing was changed."
mkdir -p "$BACKUP"
chmod 700 "$DATA" "$DATA/backups" "$BACKUP"
mapfile -t EXTRA < <(link_targets)
PLACES=("${ROOTS[@]}" "${EXTRA[@]}")
for p in "${PLACES[@]}"; do safe_place "$p"; done
printf '%s\n' "${PLACES[@]}" >"$BACKUP/places"
# Folders above the saved places that aren't there yet, deepest first: the
# put-back takes them away again if they are empty then.
for p in "${PLACES[@]}"; do
  d="$(dirname "$p")"
  while [[ "$d" == "$HOME"/* && ! -e "$d" ]]; do
    printf '%s\n' "$d"
    d="$(dirname "$d")"
  done
done | sort -u | awk '{ print length($0) "\t" $0 }' | sort -rn | cut -f2- >"$BACKUP/new-folders"
HAVE=()
for p in "${PLACES[@]}"; do [[ -e "$p" || -L "$p" ]] && HAVE+=("${p#/}"); done
if ((${#HAVE[@]})); then
  tar -C / --numeric-owner -cpf "$BACKUP/saved.tar" -- "${HAVE[@]}"
fi
snapshot "" "${PLACES[@]}" >"$BACKUP/before.manifest"
printf 'theme=%s\nservice=%s\nmoods=%s\nlook=%s\nkey=%s\nbranch=%s\n' \
  "$(theme_name)" "$(unit_active)" "$MOODS" "$LOOK" "${KEY_TAKEN//$'\n'/; }" \
  "$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)" >"$BACKUP/meta"

# The backup is checked before it is trusted: unpacked elsewhere, it has to be
# the same as what is there now.
if [[ -f "$BACKUP/saved.tar" ]]; then
  CHECK="$(mktemp -d)"
  tar -C "$CHECK" --numeric-owner -xpf "$BACKUP/saved.tar"
  SAME=yes
  snapshot "$CHECK" "${PLACES[@]}" | cmp -s - "$BACKUP/before.manifest" || SAME=no
  rm -rf -- "$CHECK"
  [[ "$SAME" == yes ]] || fail "the backup in $BACKUP is not the same as what is there. Nothing was changed."
fi

# The put-back has to work without this folder, from any branch.
mkdir -p "$BACKUP/tool"
cp -a "$ROOT/scripts" "$ROOT/shell" "$BACKUP/tool/"
rm -rf -- "$TOOL"
mkdir -p "$TOOL"
cp -a "$ROOT/scripts" "$ROOT/shell" "$TOOL/"
cp "$SELF" "$DATA/try-all.sh"
chmod 755 "$DATA/try-all.sh"
ln -sfn "$BACKUP" "$POINTER"
say "saved what is there now in $BACKUP"

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    echo "try-all: the install did not work out (reason above). Putting everything back." >&2
    put_back "$BACKUP" || true
  fi
  exit "$code"
}
trap undo_all EXIT
trap 'exit 130' INT TERM HUP

export PATH="$BIN_DIR:$PATH"

install_code

if [[ "$LOOK" == "ours" ]]; then
  say "square corners and one coding font"
  "$ROOT/scripts/look.sh"
else
  say "the square look is already on ($LOOK_STATE), so it stays as it is"
fi

case "$MOODS" in
  ours)
    say "Super+Ctrl+M for the last mood"
    "$ROOT/scripts/fit-moods.sh"
    ;;
  taken) say "Super+Ctrl+M is already used ($KEY_TAKEN), so it is left alone. The last mood comes back with: eggentic-theme mood last" ;;
  already) say "Super+Ctrl+M already brings back the last mood ($MOODS_FILE), so it stays as it is" ;;
esac

trap - EXIT
say "TRY_ALL_OK. Everything goes back with: $DATA/try-all.sh --back"
