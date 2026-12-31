package egg

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"
)

// Ink is what one cell of a drawing becomes: the main colour for "#", the
// second for "+", and nothing for ".".
type Ink struct {
	Main, Second color.RGBA
}

// CreatureInk is the theme's colours as the creatures wear them: the body in
// the accent and the details in the text colour.
func (t Theme) CreatureInk() Ink { return Ink{Main: t.Accent, Second: t.Foreground} }

// EggInk is the colours of the bar's egg: the shell in the text colour and the
// cheeks in the accent.
func (t Theme) EggInk() Ink { return Ink{Main: t.Foreground, Second: t.Accent} }

// cellAt is the colour of one cell and whether it is filled.
func cellAt(rows []string, x, y int, ink Ink) (color.RGBA, bool) {
	if y < 0 || y >= len(rows) || x < 0 || x >= len(rows[y]) {
		return color.RGBA{}, false
	}
	switch rows[y][x] {
	case '#':
		return ink.Main, true
	case '+':
		return ink.Second, true
	}
	return color.RGBA{}, false
}

// Sheet draws the drawings side by side, cols to a row, each cell scale pixels
// wide, on the theme's background. Drawings of different widths are centred in
// slots of the same size.
func Sheet(w io.Writer, t Theme, drawings [][]string, inks []Ink, cols, scale int) error {
	if len(drawings) == 0 || cols < 1 || scale < 1 || len(inks) != len(drawings) {
		return fmt.Errorf("nothing to draw")
	}
	slotW, slotH := 0, 0
	for _, d := range drawings {
		if len(d) > slotH {
			slotH = len(d)
		}
		for _, r := range d {
			if len(r) > slotW {
				slotW = len(r)
			}
		}
	}
	slotW += 4
	slotH += 4
	rows := (len(drawings) + cols - 1) / cols
	n := cols
	if len(drawings) < n {
		n = len(drawings)
	}
	img := image.NewRGBA(image.Rect(0, 0, n*slotW*scale, rows*slotH*scale))
	draw.Draw(img, img.Bounds(), image.NewUniform(t.Background), image.Point{}, draw.Src)
	for i, d := range drawings {
		w0 := 0
		for _, r := range d {
			if len(r) > w0 {
				w0 = len(r)
			}
		}
		ox := (i%cols)*slotW + (slotW-w0)/2
		oy := (i/cols)*slotH + (slotH-len(d))/2
		for y := range d {
			for x := range d[y] {
				c, ok := cellAt(d, x, y, inks[i])
				if !ok {
					continue
				}
				for py := 0; py < scale; py++ {
					for px := 0; px < scale; px++ {
						img.SetRGBA((ox+x)*scale+px, (oy+y)*scale+py, c)
					}
				}
			}
		}
	}
	return png.Encode(w, img)
}

// Terminal draws the drawings side by side in a terminal with true colour, two
// cells to a character (the upper half block), with a label under each.
func Terminal(w io.Writer, drawings [][]string, inks []Ink, labels []string) {
	const slot = 14
	height := 0
	for _, d := range drawings {
		if len(d) > height {
			height = len(d)
		}
	}
	var b strings.Builder
	for y := 0; y < height; y += 2 {
		for i, d := range drawings {
			pad := (slot - width(d)) / 2
			b.WriteString(strings.Repeat(" ", pad))
			for x := 0; x < width(d); x++ {
				top, hasTop := cellAt(d, x, y, inks[i])
				bot, hasBot := cellAt(d, x, y+1, inks[i])
				switch {
				case hasTop && hasBot:
					fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀\x1b[0m", top.R, top.G, top.B, bot.R, bot.G, bot.B)
				case hasTop:
					fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm▀\x1b[0m", top.R, top.G, top.B)
				case hasBot:
					fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm▄\x1b[0m", bot.R, bot.G, bot.B)
				default:
					b.WriteByte(' ')
				}
			}
			b.WriteString(strings.Repeat(" ", slot-pad-width(d)))
		}
		b.WriteByte('\n')
	}
	for _, l := range labels {
		r := []rune(l)
		if len(r) > slot-1 {
			r = r[:slot-1]
		}
		pad := (slot - len(r)) / 2
		b.WriteString(strings.Repeat(" ", pad) + string(r) + strings.Repeat(" ", slot-pad-len(r)))
	}
	b.WriteByte('\n')
	io.WriteString(w, b.String())
}

func width(d []string) int {
	n := 0
	for _, r := range d {
		if len(r) > n {
			n = len(r)
		}
	}
	return n
}
