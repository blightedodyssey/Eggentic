-- Square corners on windows, for an Omarchy without `omarchy hyprland corners`.
-- scripts/look.sh puts this file here and takes it away again with --back.
-- Omarchy's shell takes its corners from this same setting, so the bar, menus,
-- panels and notifications are square too.
hl.config({
  decoration = {
    rounding = 0,
  },
})
