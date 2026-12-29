#!/usr/bin/env bash
# Reads the log of Omarchy's shell and prints the lines in which our panel has a
# warning or an error. Prints nothing if there is none.
set -euo pipefail

# The shell writes this about every panel that isn't its own, each time it
# starts, because such a panel lies in a folder of its own. It is no fault.
HARMLESS='Module path "[^"]*/borderline\.panel" is outside of the config folder\.[[:space:]]*$'

grep -F 'borderline.panel' | grep -Ei 'warn|error|failed' | grep -Ev "$HARMLESS" || true
