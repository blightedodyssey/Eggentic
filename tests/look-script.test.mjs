// scripts/look.sh on a made-up desktop: stand-ins for hyprctl, fc-match and
// `omarchy hyprland corners` in a home folder of its own.
import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const script = new URL('../scripts/look.sh', import.meta.url).pathname
const hookSource = new URL('../shell/omarchy/eggentic-one-font.sh', import.meta.url).pathname

function desktop({ corners = 'theme', font = 'JetBrainsMono Nerd Font', withCornersCommand = true } = {}) {
  const home = mkdtempSync(join(tmpdir(), 'look-'))
  const bin = join(home, 'bin')
  mkdirSync(bin)
  const tool = (name, body) => {
    writeFileSync(join(bin, name), `#!/usr/bin/env bash\n${body}\n`)
    chmodSync(join(bin, name), 0o755)
  }
  tool('hyprctl', `echo "$*" >>"${home}/hyprctl.log"; [[ "$*" == "-j version" ]] && echo '{}'; exit 0`)
  tool('fc-match', `printf '%s' "${font}"`)
  if (withCornersCommand) {
    writeFileSync(join(home, 'corners'), corners)
    tool('omarchy-hyprland-corners', `if (($# == 0)); then cat "${home}/corners"; else printf '%s' "$1" >"${home}/corners"; fi`)
  }
  const run = (...args) => spawnSync('bash', [script, ...args], {
    encoding: 'utf8',
    env: { HOME: home, PATH: `${bin}:/usr/bin:/bin`, XDG_STATE_HOME: join(home, '.local/state') },
  })
  const toml = join(home, '.config/omarchy/shell.toml')
  const hook = join(home, '.config/omarchy/hooks/font-set.d/eggentic-one-font')
  const state = join(home, '.local/state/eggentic/look.state')
  const ourCorners = join(home, '.local/state/omarchy/toggles/hypr/eggentic-corners.lua')
  const cornersNow = () => readFileSync(join(home, 'corners'), 'utf8')
  return { home, run, toml, hook, state, ourCorners, cornersNow }
}

const ok = (r) => assert.equal(r.status, 0, r.stdout + r.stderr)

test('square corners by Omarchy\'s own command, and one font next to the text size', () => {
  const d = desktop()
  const before = '# mine\n[font]\nbase-size = 14\n\n[bar]\nsize-horizontal = 30\n'
  mkdirSync(join(d.home, '.config/omarchy'), { recursive: true })
  writeFileSync(d.toml, before)

  const r = d.run()
  ok(r)
  assert.match(r.stdout, /LOOK_OK/)
  assert.equal(d.cornersNow(), 'sharp')
  assert.ok(!existsSync(d.ourCorners), 'no file of ours when Omarchy has the command')
  const after = readFileSync(d.toml, 'utf8')
  assert.match(after, /\[font\]\nbase-size = 14\n\nfamily = "JetBrainsMono Nerd Font"\n\[bar\]\nsize-horizontal = 30\n/)
  assert.equal(readFileSync(d.hook, 'utf8'), readFileSync(hookSource, 'utf8'))

  // `omarchy font set` runs the hook with the new font.
  const h = spawnSync('bash', [d.hook, 'CaskaydiaMono Nerd Font'], { encoding: 'utf8', env: { HOME: d.home, PATH: '/usr/bin:/bin' } })
  ok(h)
  assert.match(readFileSync(d.toml, 'utf8'), /family = "CaskaydiaMono Nerd Font"/)
  assert.equal((readFileSync(d.toml, 'utf8').match(/family =/g) || []).length, 1)

  const back = d.run('--back')
  ok(back)
  assert.match(back.stdout, /LOOK_BACK_OK/)
  assert.equal(d.cornersNow(), 'theme')
  assert.equal(readFileSync(d.toml, 'utf8'), before)
  assert.ok(!existsSync(d.hook) && !existsSync(d.state))
})

test('a font the person had chosen for the shell comes back', () => {
  const d = desktop()
  mkdirSync(join(d.home, '.config/omarchy'), { recursive: true })
  const before = '[font]\nfamily = "Iosevka"\n'
  writeFileSync(d.toml, before)
  ok(d.run())
  assert.equal(readFileSync(d.toml, 'utf8'), '[font]\nfamily = "JetBrainsMono Nerd Font"\n')
  ok(d.run('--back'))
  assert.equal(readFileSync(d.toml, 'utf8'), before)
})

test('without the command, a file of its own; and a shell.toml it made goes again', () => {
  const d = desktop({ withCornersCommand: false })
  ok(d.run())
  assert.match(readFileSync(d.ourCorners, 'utf8'), /rounding = 0/)
  assert.match(readFileSync(join(d.home, 'hyprctl.log'), 'utf8'), /^reload$/m)
  assert.equal(readFileSync(d.toml, 'utf8'), '[font]\nfamily = "JetBrainsMono Nerd Font"\n')
  ok(d.run('--back'))
  assert.ok(!existsSync(d.ourCorners) && !existsSync(d.toml) && !existsSync(d.hook))
})

test('corners that were square already, or that the person changed since, stay', () => {
  const d = desktop({ corners: 'sharp' })
  ok(d.run())
  ok(d.run('--back'))
  assert.equal(d.cornersNow(), 'sharp')

  const e = desktop({ corners: 'theme' })
  ok(e.run())
  writeFileSync(join(e.home, 'corners'), 'rounded')
  ok(e.run('--back'))
  assert.equal(e.cornersNow(), 'rounded')
})

test('it changes nothing when it can\'t do all of it', () => {
  const noFont = desktop({ font: '' })
  const r = noFont.run()
  assert.notEqual(r.status, 0)
  assert.match(r.stderr, /Nothing was changed/)
  assert.equal(noFont.cornersNow(), 'theme')
  assert.ok(!existsSync(noFont.toml) && !existsSync(noFont.state) && !existsSync(noFont.hook))

  const odd = desktop({ font: 'Bad;Font' })
  assert.notEqual(odd.run().status, 0)
  assert.equal(odd.cornersNow(), 'theme')

  // A step that fails halfway: Omarchy doesn't take the square corners.
  const stuck = desktop()
  mkdirSync(join(stuck.home, '.config/omarchy'), { recursive: true })
  writeFileSync(stuck.toml, '[font]\nbase-size = 13\n')
  writeFileSync(join(stuck.home, 'bin/omarchy-hyprland-corners'), `#!/usr/bin/env bash\ncat "${stuck.home}/corners"\n`)
  const half = stuck.run()
  assert.notEqual(half.status, 0)
  assert.match(half.stderr, /Everything is as before/)
  assert.equal(readFileSync(stuck.toml, 'utf8'), '[font]\nbase-size = 13\n')
  assert.ok(!existsSync(stuck.state) && !existsSync(stuck.hook))

  const twice = desktop()
  ok(twice.run())
  const again = twice.run()
  assert.notEqual(again.status, 0)
  assert.match(again.stderr, /already on/)

  const nothing = desktop()
  assert.notEqual(nothing.run('--back').status, 0)
})

test('the hook takes only names of fonts', () => {
  const d = desktop()
  for (const bad of ['a"b', "x' = 1", '[bar]', 'a\nb']) {
    const h = spawnSync('bash', [hookSource, bad], { encoding: 'utf8', env: { HOME: d.home, PATH: '/usr/bin:/bin' } })
    assert.notEqual(h.status, 0, bad)
  }
  assert.ok(!existsSync(d.toml))
})
