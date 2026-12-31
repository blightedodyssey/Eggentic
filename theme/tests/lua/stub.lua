-- Runs a theme's hyprland.lua against stand-ins for Omarchy quattro's `hl` and `o`, and checks
-- what it asks for. Used by tests/hyprland_lua.rs.
calls = {}
hl = { config = function(t) table.insert(calls, t) end }
o = { window = function(m, r) table.insert(calls, {match = m, rules = r}) end }
dofile(arg[1])
local c = calls[1]
assert(c.general.col.active_border:match("^#%x%x%x%x%x%x$"), "active border")
assert(c.general.col.inactive_border == "rgba(595959aa)")
assert(c.group.col.border_active == c.general.col.active_border)
assert(c.decoration.rounding == 0)
assert(calls[2].match.tag == "pop" and calls[2].rules.rounding == 0)
print("hyprland.lua OK: " .. #calls .. " calls, border " .. c.general.col.active_border)
