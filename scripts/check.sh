#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "[1/9] Go race tests"
go test -race -count=1 ./...

echo "[2/9] Coordinator acceptance matrices"
go run ./cmd/borderline-panel preview >/dev/null
go run ./cmd/borderline-panel make >/dev/null
node --test tests/make-model.test.mjs
go run ./cmd/borderline-panel restore >/dev/null
go run ./cmd/borderline-panel replay >/dev/null
go run ./cmd/borderline-panel measure >/dev/null

echo "[3/9] Plugin model tests"
node --test tests/plugin-model.test.mjs tests/arrange-model.test.mjs tests/look.test.mjs tests/sharp-look.test.mjs tests/look-script.test.mjs
node --test tests/egg.test.mjs
node --test tests/mode-wheel.test.mjs
node --test tests/skin.test.mjs tests/creatures.test.mjs tests/fit-skins.test.mjs

echo "[4/9] Omarchy plugin validation"
if command -v omarchy >/dev/null 2>&1; then
  omarchy plugin validate shell/plugins/borderline.panel
  omarchy plugin validate shell/plugins/eggentic.modes
  omarchy plugin validate shell/plugins/eggentic.creatures
else
  echo "  skipped (omarchy CLI not installed in this environment)"
fi
node --test tests/shell-log.test.mjs

echo "[5/9] Zero external Go dependencies"
if grep -Eq '^[[:space:]]*require[[:space:]]' go.mod; then
  echo "FAIL: external dependency found in go.mod" >&2
  exit 1
fi

echo "[6/9] Single logic-file 500-line cap"
while IFS= read -r f; do
  lines=$(wc -l < "$f")
  if (( lines > 500 )); then
    echo "FAIL: $f has $lines lines (limit: 500)" >&2
    exit 1
  fi
done < <(find cmd internal shell/plugins -type f \( -name '*.go' -o -name '*.js' -o -name '*.qml' \) | sort)

echo "[7/9] QML Text.PlainText guard"
while IFS= read -r f; do
  if [[ "$(basename "$f")" == "PlainText.qml" ]]; then
    continue
  fi
  if grep -En '(^|[^A-Za-z0-9_])Text[[:space:]]*\{' "$f"; then
    echo "FAIL: raw Text{} found in $f; use PlainText instead" >&2
    exit 1
  fi
done < <(find shell/plugins -type f -name '*.qml' | sort)

echo "[8/9] Public release redaction audit"
REDACT_RE='(/home/[a-zA-Z0-9._-]+/|[A-Za-z]:\\Users\\|[A-Za-z0-9-]+\.ts\.net|\b192\.168\.[0-9]+\.[0-9]+\b|\b10\.[0-9]+\.[0-9]+\.[0-9]+\b|BEGIN [A-Z ]*PRIVATE KEY|ghp_[A-Za-z0-9]{10,}|sk-[A-Za-z0-9]{10,})'
if git grep --untracked -nI -E "$REDACT_RE" -- . ':!scripts/check.sh'; then
  echo "FAIL: potential unredacted private path, hostname, IP, or secret found" >&2
  exit 1
fi

echo "[9/9] Relative Markdown links"
node -e '
const fs = require("fs");
const path = require("path");
const files = ["README.md", "AGENTS.md", "HANDOFF.md", ...fs.readdirSync("docs").filter((f) => f.endsWith(".md")).map((f) => path.join("docs", f))];
let broken = 0;
for (const f of files) {
  if (!fs.existsSync(f)) continue;
  const txt = fs.readFileSync(f, "utf8");
  const re = /\[[^\]]+\]\(([^)#]+)(?:#[^)]+)?\)/g;
  let m;
  while ((m = re.exec(txt)) !== null) {
    const target = m[1].trim();
    if (/^(https?:\/\/|mailto:)/.test(target)) continue;
    const resolved = path.resolve(path.dirname(f), target);
    if (!fs.existsSync(resolved)) {
      console.error("BROKEN LINK:", f, "->", target);
      broken++;
    }
  }
}
if (broken > 0) process.exit(1);
'

echo "ALL CHECKS PASSED"
