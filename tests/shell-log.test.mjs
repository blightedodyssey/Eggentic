// What scripts/smoke-live-ipc.sh takes for a fault of the panel in the log of
// Omarchy's shell. An install goes back when it finds one.
import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("../scripts/shell-log-faults.sh", import.meta.url));

function faults(...lines) {
  const run = spawnSync(script, { input: lines.join("\n") + "\n", encoding: "utf8" });
  assert.equal(run.status, 0, run.stderr);
  return run.stdout.split("\n").filter(Boolean);
}

const tag = "Dec 28 19:32:31 laptop omarchy-shell[2538]: ";
const folder = "/srv/me/.config/omarchy/plugins/borderline.panel";
const outside = `${tag}  WARN quickshell.qmlscanner: Module path "${folder}" is outside of the config folder.`;
const broken = `${tag}  WARN scene: @${folder}/BarWidget.qml[12:3]: TypeError: Cannot read property 'x' of undefined`;

test("the shell's note about a panel outside of its own folder is no fault", () => {
  assert.deepEqual(faults(outside), []);
  assert.deepEqual(faults(outside.replace("WARN quickshell.qmlscanner", "\x1b[33mWARN\x1b[97m quickshell.qmlscanner\x1b[0m")), []);
});

test("a real fault still counts, also next to that note", () => {
  assert.deepEqual(faults(broken), [broken]);
  assert.deepEqual(faults(outside, broken, outside), [broken]);
  const missing = `${tag} ERROR: Failed to load ${folder}/BarWidget.qml: file not found`;
  assert.deepEqual(faults(missing), [missing]);
});

test("a fault that only quotes the note still counts", () => {
  const more = `${outside} ERROR: ${folder}/BarWidget.qml could not be loaded`;
  assert.deepEqual(faults(more), [more]);
});

test("other panels and quiet lines are not ours to judge", () => {
  assert.deepEqual(faults(broken.replaceAll("borderline.panel", "somebody.else")), []);
  assert.deepEqual(faults(`${tag} DEBUG qml: loaded ${folder}`), []);
  assert.deepEqual(faults(""), []);
});
