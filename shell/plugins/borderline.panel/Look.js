// The panel's colours that Omarchy has no name for. All of them come from the
// theme in use, except the orange of warnings and permissions, which means the
// same in every theme. Free of Qt, so that Node tests can check them.

var DARK = rgb("#A04800"), LIGHT = rgb("#F4B886") // The two shades of orange.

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

// The frame of warnings and permissions.
function orange(popups) {
  return hex(contrast(LIGHT, popups.background) >= contrast(DARK, popups.background) ? LIGHT : DARK)
}

// The same as text, which needs more. On a background of middling light it is
// a little darker or lighter than the frame.
function orangeText(popups) {
  var c = rgb(orange(popups))
  var end = rgb(hex(c) === hex(LIGHT) ? "#ffffff" : "#000000")
  var card = mix(popups.background, popups.text, 0.08)
  while (Math.min(contrast(c, popups.background), contrast(c, card)) < 4.5 && contrast(c, end) > 1.1) c = mix(c, end, 0.05)
  return hex(c)
}

function orangeSurface(popups) {
  return hex(mix(popups.background, rgb(orange(popups)), 0.12))
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    contrast: contrast, rgb: rgb, surface: surface, quiet: quiet, line: line, on: on, orange: orange, orangeText: orangeText, orangeSurface: orangeSurface
  }
}
