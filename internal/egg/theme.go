package egg

import (
	"bufio"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Theme is the three colours the egg needs from an Omarchy theme.
type Theme struct {
	Background color.RGBA
	Foreground color.RGBA
	Accent     color.RGBA
}

// Fallback is the colours of themes/eggentic-preview, for when no theme is
// found.
var Fallback = Theme{
	Background: color.RGBA{0x15, 0x1a, 0x2c, 0xff},
	Foreground: color.RGBA{0xf5, 0xf5, 0xff, 0xff},
	Accent:     color.RGBA{0xbc, 0xaf, 0xff, 0xff},
}

// CurrentThemeFile is the colors.toml of the theme in use, or "" if there is
// none. Newer Omarchy keeps the current theme in the state folder, older Omarchy
// in the config folder.
func CurrentThemeFile() string {
	home, _ := os.UserHomeDir()
	var dirs []string
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		dirs = append(dirs, d)
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "state"))
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		dirs = append(dirs, d)
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".config"))
	}
	for _, d := range dirs {
		f := filepath.Join(d, "omarchy", "current", "theme", "colors.toml")
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

// ReadTheme reads background, foreground and accent from a colors.toml. A
// colour that is missing keeps the fallback's.
func ReadTheme(path string) (Theme, error) {
	f, err := os.Open(path)
	if err != nil {
		return Theme{}, err
	}
	defer f.Close()
	t := Fallback
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, val, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = tomlString(val)
		var dst *color.RGBA
		switch key {
		case "background":
			dst = &t.Background
		case "foreground":
			dst = &t.Foreground
		case "accent":
			dst = &t.Accent
		default:
			continue
		}
		c, err := parseHex(val)
		if err != nil {
			return Theme{}, fmt.Errorf("%s: %s: %v", path, key, err)
		}
		*dst = c
	}
	return t, sc.Err()
}

// tomlString is the quoted string at the start of a TOML value, without what
// comes after it.
func tomlString(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : 1+end]
		}
	}
	return v
}

func parseHex(s string) (color.RGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.RGBA{}, fmt.Errorf("%q is not a colour like #12abef", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%q is not a colour like #12abef", s)
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}, nil
}

// Faded is c moved a third of the way to the background, for the eggs of kinds
// that haven't hatched yet.
func (t Theme) Faded(c color.RGBA) color.RGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*1 + int(b)*2) / 3) }
	return color.RGBA{mix(c.R, t.Background.R), mix(c.G, t.Background.G), mix(c.B, t.Background.B), 0xff}
}
