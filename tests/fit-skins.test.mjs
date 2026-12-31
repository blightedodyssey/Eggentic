// scripts/fit-skins.sh and the real command, on a made-up home with stand-ins
// for Omarchy. Needs the built command, so it is skipped where there is none.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'

const ROOT = fileURLToPath(new URL('..', import.meta.url))
const BUILT = ['debug', 'release'].map((k) => join(ROOT, 'theme/target', k)).find((d) => existsSync(join(d, 'eggentic-theme')))

test('packs and hook go in, a skin goes on and off, and --back leaves nothing', { skip: !BUILT && 'eggentic-theme is not built' }, () => {
  const home = mkdtempSync(join(tmpdir(), 'skins-'))
  try {
    const bin = join(home, 'bin')
    const current = join(home, '.local/state/omarchy/current/theme.name')
    const stand = (name, body) => writeFileSync(join(bin, name), `#!/bin/bash\n${body}\n`, { mode: 0o755 })
    for (const d of [bin, join(home, '.config/omarchy/themes/mine'), join(home, '.local/state/omarchy/current')]) mkdirSync(d, { recursive: true })
    writeFileSync(join(home, '.config/omarchy/themes/mine/colors.toml'), 'background = "#101010"\nforeground = "#f0f0f0"\n')
    writeFileSync(current, 'mine\n')
    for (const quiet of ['hyprctl', 'pacman', 'omarchy-theme-unpack']) stand(quiet, 'exit 0')
    // Omarchy's shell knows the plugin folders, and which of them are on.
    const calls = join(home, 'calls'), on = join(home, 'on')
    stand('omarchy-shell', 'exit 0')
    stand('omarchy', `echo "$*" >>${calls}
case "$1 $2" in
  "plugin list") [[ -e ${on}.seen ]] || { touch ${on}.seen; echo "[]"; exit; }; [[ -e ${on} ]] && e=true || e=false; echo "[{\\"id\\":\\"eggentic.creatures\\",\\"enabled\\":$e}]" ;;
  "plugin enable") touch ${on} ;;
  "plugin disable") rm ${on} ;;
  "restart shell") [[ ! -e ${on}.locked ]] ;;
esac`)
    const said = (line) => readFileSync(calls, 'utf8').split('\n').filter((l) => l === line).length
    // As Omarchy does: the theme, then its hooks, with what the caller set around them.
    stand('omarchy-theme-set', `echo "$1" >${current}\nfor h in "$HOME"/.config/omarchy/hooks/theme-set.d/*; do bash "$h" "$1"; done`)
    const env = { HOME: home, PATH: `${bin}:${BUILT}:/usr/bin:/bin` }
    const go = (cmd, ...args) => spawnSync(cmd, args, { encoding: 'utf8', env })
    const ok = (cmd, ...args) => { const r = go(cmd, ...args); assert.equal(r.status, 0, `${args}: ${r.stderr}`); return r.stdout }
    const script = join(ROOT, 'scripts/fit-skins.sh')
    const hook = join(home, '.config/omarchy/hooks/theme-set.d/eggentic-skin')
    const now = () => { try { return JSON.parse(readFileSync(join(home, '.local/state/eggentic/skin/now.json'), 'utf8')).skin } catch { return null } }

    assert.match(ok('bash', script), /FIT_SKINS_OK/)
    assert.match(ok('bash', script), /FIT_SKINS_OK/, 'twice is fine')
    assert.ok(existsSync(hook))
    const crew = join(home, '.config/omarchy/plugins/eggentic.creatures')
    assert.ok(existsSync(on), 'the creatures are on')
    assert.equal(said('plugin enable eggentic.creatures'), 1)
    assert.equal(said('restart shell'), 0, 'nothing new, so no restart')
    // Everything a file of the plugin names is there.
    const files = readdirSync(crew)
    for (const f of files.filter((f) => f.endsWith('.qml'))) {
      for (const [, js] of readFileSync(join(crew, f), 'utf8').matchAll(/^import "([^"]+)"/gm)) assert.ok(files.includes(js), `${f} wants ${js}`)
    }
    for (const f of ['Creatures.qml', 'Crew.qml', 'Agents.qml', 'CreatureRow.qml', 'Paper.qml', 'PlainText.qml', 'SkinSource.qml', 'manifest.json']) assert.ok(files.includes(f), f)
    writeFileSync(join(crew, 'Stand.js'), '// old')
    assert.match(ok('bash', script), /FIT_SKINS_OK/)
    assert.equal(said('restart shell'), 1, 'a running shell keeps old code')
    writeFileSync(join(crew, 'Stand.js'), '// old')
    writeFileSync(`${on}.locked`, '')
    assert.match(go('bash', script).stderr, /didn't restart/)
    rmSync(`${on}.locked`)
    ok('bash', script)
    assert.equal(said('restart shell'), 3, 'the next run goes on with it')
    assert.ok(!existsSync(join(crew, '.unfinished')))
    ok('eggentic-theme', 'skin', 'cozy')
    assert.equal(now(), 'cozy')
    ok('eggentic-theme', 'skin', 'mode', 'showdown')
    assert.equal(now(), 'showdown')
    ok('eggentic-theme', 'skin', 'mode', 'off')
    assert.equal(now(), 'cozy')
    assert.notEqual(go('eggentic-theme', 'skin', 'mode', '../x').status, 0, 'the second copy hands its result on')
    ok('omarchy-theme-set', 'mine')
    assert.equal(now(), null, 'the hook tidies up')
    assert.equal(readFileSync(current, 'utf8'), 'mine\n')
    ok('eggentic-theme', 'skin', 'cozy')
    assert.match(ok('bash', script, '--back'), /BACK_OK/)
    assert.equal(readFileSync(current, 'utf8'), 'mine\n')
    assert.ok(!existsSync(hook))
    assert.ok(!existsSync(on) && !existsSync(crew), 'the creatures are gone')
    assert.deepEqual(readdirSync(join(home, '.local/share/eggentic/skins')), [])
    assert.deepEqual(readdirSync(join(home, '.config/omarchy/themes')), ['mine'])
  } finally {
    rmSync(home, { recursive: true, force: true })
  }
})
