-- Border-line's place on the desktop. scripts/fit-desktop.sh put this file here
-- and takes it away again with --back. Omarchy loads every file in this folder
-- after your own settings, so none of those had to be edited.
-- numbers put on the bar: @NUMBERS@

o.window("^org\\.omarchy\\.borderline$", { workspace = "@WORKSPACE@" })

-- Goes to the window if it is open, wherever it is, and opens it otherwise.
o.bind("SUPER + B", "Border-line", "omarchy-launch-or-focus-tui borderline")
o.bind("SUPER + Y", "Border-line's panel in the bar", { panel = "@PANEL@" })

-- At login it opens in the background, after the desktop is up. Without a
-- project it shows the list of projects and starts no agent.
hl.on("hyprland.start", function()
  hl.exec_cmd("sleep 3; exec omarchy-launch-tui borderline", { workspace = "@WORKSPACE@ silent" })
end)
