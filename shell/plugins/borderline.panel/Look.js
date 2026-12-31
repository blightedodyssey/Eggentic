// The panel's colours that Omarchy has no name for. All of them come from the
// theme in use: warnings and permissions take the theme's own warning colour,
// Omarchy's Color.warning. Free of Qt, so that Node tests can check them.

function channel(v) {
  return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)
}

// How well one reads on the other, from 1 to 21. Small text needs 4.5.
function contrast(a, b) {
  var light = function(c) { return 0.2126 * channel(c.r) + 0.7152 * channel(c.g) + 0.0722 * channel(c.b) }
  var x = light(a), y = light(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

function rgb(hex) {
  var at = function(i) { return parseInt(hex.slice(i, i + 2), 16) / 255 }
  return { r: at(1), g: at(3), b: at(5) }
}

function hex(c) {
  return "#" + [c.r, c.g, c.b].map(function(v) {
    return ("0" + Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16)).slice(-2)
  }).join("")
}

// a with a part of b in it, from 0 to 1.
function mix(a, b, part) {
  var one = function(k) { return a[k] + (b[k] - a[k]) * part }
  return { r: one("r"), g: one("g"), b: one("b") }
}

// Behind a card, a little off the panel.
function surface(popups) {
  return hex(mix(popups.background, popups.text, 0.08))
}

// Text of second rank: as quiet as it can be while it still reads on a card.
function quiet(popups) {
  var card = mix(popups.background, popups.text, 0.08)
  for (var part = 0.4; part > 0; part -= 0.05) {
    var c = mix(popups.text, popups.background, part)
    if (contrast(c, card) >= 5) return hex(c)
  }
  return hex(popups.text)
}

// Lines around cards and buttons. The theme's own popups.border is for the
// panel, and often as bright as the colour of what is chosen.
function line(popups) {
  return hex(mix(popups.background, popups.text, 0.25))
}

// Text on a button that is filled with a colour of the theme.
function on(fill, popups) {
  var best = null
  var all = [popups.background, popups.text, rgb("#000000"), rgb("#ffffff")]
  for (var i = 0; i < all.length; i++) {
    if (contrast(fill, all[i]) >= 4.5) return hex(all[i])
    if (best === null || contrast(fill, all[i]) > contrast(fill, best)) best = all[i]
  }
  return hex(best)
}

// The theme's warning colour, a little darker on a light panel or lighter on a
// dark one until it reads on the panel and on a card at least as well as it
// must. A theme whose warning already reads keeps its very colour.
function readable(popups, warning, least) {
  var c = { r: warning.r, g: warning.g, b: warning.b }
  var end = contrast(rgb("#000000"), popups.background) > contrast(rgb("#ffffff"), popups.background)
    ? rgb("#000000") : rgb("#ffffff")
  var card = mix(popups.background, popups.text, 0.08)
  for (var i = 0; i < 40 && Math.min(contrast(c, popups.background), contrast(c, card)) < least; i++) c = mix(c, end, 0.05)
  return hex(c)
}

// The frame of warnings and permissions.
function warning(popups, theme) {
  return readable(popups, theme, 3)
}

// The same as text, which needs more.
function warningText(popups, theme) {
  return readable(popups, theme, 4.5)
}

function warningSurface(popups, theme) {
  return hex(mix(popups.background, rgb(warning(popups, theme)), 0.12))
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    contrast: contrast, rgb: rgb, surface: surface, quiet: quiet, line: line, on: on, warning: warning, warningText: warningText, warningSurface: warningSurface
  }
}
