# The mode wheel

[Project home](../README.md)

Super+E opens the wheel when no mode is on. It shows every mode round a ring,
each with its creature, and the one under the cursor big in the middle.

- **Left or Up / Right or Down:** one mode back or on, round the ring.
- **A letter:** the next mode whose name starts with it. S again and again goes
  Showdown, Sabotage, S.W.A.T., Snowball.
- **Enter:** that mode goes on, and the wheel closes.
- **Escape, or Super+E again:** the wheel closes and nothing changes.
- **Super+E while a mode is on:** that mode is left, and no wheel opens. To go
  from one mode to another, press it twice.

Only one mode is on at a time. It is kept in `$XDG_STATE_HOME/eggentic/mode`,
written by `shell/plugins/eggentic.modes/mode.sh`, which ends as soon as it has
written it. Nothing is watched, timed or drawn while the wheel is closed.

The modes are a stand-in list in `Modes.js`, with the shape the real ones will
keep. What a mode does to the whole desktop goes into `apply_desktop` in
`mode.sh` once the skins are planned; `mode.sh desktop off` switches that part
off, and `mode.sh desktop on` back on. Today it does nothing.

`./scripts/deploy-local.sh` installs the wheel as the plugin `eggentic.modes`
and switches it on, and `./scripts/fit-desktop.sh` gives it Super+E. It refuses
if Super+E is already taken on the computer, or the wheel isn't switched on. To take it away again:
`./scripts/fit-desktop.sh --back`, `omarchy plugin disable eggentic.modes`, and
remove `~/.config/omarchy/plugins/eggentic.modes`.

![The wheel on Detective](../previews/mode-wheel-detective.png)

The picture is drawn from the plugin's own lists in a Tokyo Night look, not
taken from a desktop.
