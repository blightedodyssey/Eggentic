-- Border-line's place on the desktop. scripts/fit-desktop.sh put this file here
-- and takes it away again with --back. Omarchy loads every file in this folder
-- after your own settings, so none of those had to be edited.
-- numbers put on the bar: @NUMBERS@
-- and on the bar of the theme: @THEME@

o.window("^org\\.omarchy\\.borderline$", { workspace = "@WORKSPACE@" })

-- Goes to the window if it is open, wherever it is, and opens it otherwise. The
-- whole name counts, so that no window with that name in its title is taken.
-- It starts in the home folder, where the app shows the list of projects.
o.bind("SUPER + B", "Border-line", "cd; omarchy-launch-or-focus '^org\\.omarchy\\.borderline$' 'omarchy-launch-tui borderline'")
o.bind("SUPER + Y", "Border-line's panel in the bar", { panel = "@PANEL@" })
-- The mode wheel. With no mode on it shows them all; with one on, the same key
-- leaves it. Super+E is free in Omarchy's own bindings.
o.bind("SUPER + E", "Eggentic's mode wheel", { panel = "eggentic.modes" })

-- At login it opens in the background, after the desktop is up. Without a
-- project it shows the list of projects and starts no agent. It doesn't open
-- when Super+B was faster.
hl.on("hyprland.start", function()
  hl.exec_cmd("cd; sleep 3; pgrep -f '[o]rg.omarchy.borderline' || exec omarchy-launch-tui borderline", { workspace = "@WORKSPACE@ silent" })
end)
