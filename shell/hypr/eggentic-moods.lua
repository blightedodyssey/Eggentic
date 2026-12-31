-- Eggentic's mood key. scripts/fit-moods.sh put this file here and takes it
-- away again with --back. Omarchy loads every file in this folder after your
-- own settings, so none of those had to be edited.
--
-- Super+Ctrl+M brings back the last mood, with no agent: the same colours,
-- spacing and movement as when it was last put on. It closes nothing.
o.bind("SUPER + CTRL + M", "Eggentic: bring back the last mood", "'@BIN@' mood last >/dev/null || notify-send -a Eggentic 'The last mood did not come back' 'eggentic-theme mood last in a terminal says why'")
