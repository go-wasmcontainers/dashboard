package ui

import (
	"math"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// TestContrastRatioKnownValues validates the measure on values the WCAG
// definition fixes: black on white is 21:1, a colour on itself 1:1, and
// #767676 on white the well-known 4.54:1.
func TestContrastRatioKnownValues(t *testing.T) {
	for _, c := range []struct {
		a, b toolkit.RGBA
		want float64
	}{
		{toolkit.RGB(0, 0, 0), toolkit.RGB(255, 255, 255), 21},
		{toolkit.RGB(0x12, 0x34, 0x56), toolkit.RGB(0x12, 0x34, 0x56), 1},
		{toolkit.RGB(0x76, 0x76, 0x76), toolkit.RGB(255, 255, 255), 4.54},
	} {
		if got := toolkit.ContrastRatio(c.a, c.b); math.Abs(got-c.want) > 0.01 {
			t.Errorf("ContrastRatio(%v, %v) = %.3f, want %.2f", c.a, c.b, got, c.want)
		}
	}
}

// themeSpy records the theme its Draw was given.
type themeSpy struct {
	toolkit.Widget
	got *toolkit.Theme
}

func (s *themeSpy) Draw(_ painter.Painter, th *toolkit.Theme) { s.got = th }

// TestTermPageKeepsTheStripTheme: a terminal page draws in the terminal's
// colours while the notebook's tab strip keeps the app theme, so the inactive
// labels read (OnSurface over SurfaceAlt, >= 4.5:1) in both themes. Handing
// the whole notebook the terminal theme drew them in light ink on the light
// strip (about 1.3:1) whenever Logs or Shell was active.
func TestTermPageDrawsInTerminalColours(t *testing.T) {
	for name, th := range map[string]*toolkit.Theme{"light": Light(), "dark": Dark()} {
		spy := &themeSpy{Widget: toolkit.NewLabel("")}
		nb := toolkit.NewNotebook()
		nb.AddTab("Logs", termPage{spy})
		nb.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 200, H: 100})
		nb.Draw(painter.NewPixelPainter(make([]byte, 200*100*4), 200, 100), th)
		if spy.got == nil || spy.got.Surface != termBG || spy.got.OnSurface != termFG {
			t.Errorf("%s: page theme %+v, want the terminal's colours", name, spy.got)
		}
		if r := toolkit.ContrastRatio(th.OnSurface, th.SurfaceAlt); r < 4.5 {
			t.Errorf("%s: tab label %.2f:1 on the strip, want >= 4.5", name, r)
		}
	}
}

// TestTermPageKeepsTheStripTheme goes through Scene.paint: with Logs or
// Shell active, the detail notebook's tab strip must not be drawn in the
// terminal's ink (termFG). Painting the whole notebook with termTheme there
// put that light ink on the light strip; the pages alone take the theme.
func TestTermPageKeepsTheStripTheme(t *testing.T) {
	r := newRig(t)
	for name, tab := range map[string]int{"Logs": 0, "Shell": shellTab} {
		r.s.detail.Active().Set(tab)
		r.frame()
		d := r.s.detail.Bounds()
		count := func(c toolkit.RGBA, y0, y1 int) int {
			n := 0
			for y := y0; y < y1 && y < r.s.h; y++ {
				for x := d.X; x < d.X+d.W && x < r.s.w; x++ {
					o := (y*r.s.w + x) * 4
					if r.buf[o] == c.R && r.buf[o+1] == c.G && r.buf[o+2] == c.B {
						n++
					}
				}
			}
			return n
		}
		if n := count(termFG, d.Y, d.Y+u(20)); n > 0 {
			t.Errorf("%s active: %d pixels of the tab strip are in the terminal's ink, want 0", name, n)
		}
		// Positive controls: the strip was drawn (app ink on it), and the page
		// below it still wears the terminal's ground.
		if n := count(r.s.theme.OnSurface, d.Y, d.Y+u(20)); n == 0 {
			t.Errorf("%s active: no app-ink pixel in the tab strip: not drawn", name)
		}
		if n := count(termBG, d.Y+u(30), d.Y+d.H); n == 0 {
			t.Errorf("%s active: the page lost the terminal's ground", name)
		}
	}
}

// TestBorderContrast: the border delimits panels and tables against every
// ground it touches with at least 3:1 (WCAG 2.2 SC 1.4.11), in both themes.
func TestBorderContrast(t *testing.T) {
	for name, th := range map[string]*toolkit.Theme{"light": Light(), "dark": Dark()} {
		for ground, c := range map[string]toolkit.RGBA{
			"background": th.Background, "surface": th.Surface, "surface-alt (header, sidebar)": th.SurfaceAlt,
		} {
			r := toolkit.ContrastRatio(th.Border, c)
			t.Logf("%s border on %s: %.2f:1", name, ground, r)
			if r < 3 {
				t.Errorf("%s border on %s: %.2f:1, want >= 3", name, ground, r)
			}
		}
	}
}

// TestNavContrast measures the navigation's ink against its card ground in
// both themes (WCAG 2.1 SC 1.4.3 for the labels, 4.5:1; SC 1.4.11 for the
// icons, 3:1): the unselected rows (OnSurface over the card's Surface) and
// the selected row (the accent ink over the accent fill). In dark the selected
// row was white over the light brand accent, about 2:1.
func TestNavContrast(t *testing.T) {
	for name, th := range map[string]*toolkit.Theme{"light": Light(), "dark": Dark()} {
		for row, c := range map[string][2]toolkit.RGBA{
			"unselected": {th.OnSurface, th.Surface},
			"selected":   {th.Extra["OnAccent"], th.Accent},
		} {
			r := toolkit.ContrastRatio(c[0], c[1])
			t.Logf("%s nav %s ink on its ground: %.2f:1", name, row, r)
			if r < 4.5 { // text; the icons (>= 3:1) share the ink, so they pass with it
				t.Errorf("%s nav %s: %.2f:1, want >= 4.5 (text) and >= 3 (icons)", name, row, r)
			}
		}
	}
}

// TestCardBorderIsSofterThanTableEdge: the cards' outline is the softer
// Slate one while the theme's Border (table edges) keeps 3:1 against the
// grounds (TestBorderContrast); the card border is genuinely less contrasted
// than the table edge, and still visible against the page.
func TestCardBorderIsSofterThanTableEdge(t *testing.T) {
	for name, dark := range map[string]bool{"light": false, "dark": true} {
		th := Light()
		if dark {
			th = Dark()
		}
		ct := cardTheme(th, dark)
		edge := toolkit.ContrastRatio(th.Border, th.Surface)
		soft := toolkit.ContrastRatio(ct.Border, th.Surface)
		t.Logf("%s: table edge %.2f:1, card border %.2f:1 on the card", name, edge, soft)
		if soft >= edge {
			t.Errorf("%s: card border %.2f:1 is not softer than the table edge %.2f:1", name, soft, edge)
		}
		if ct.Border == th.Border || ct.Surface != th.Surface {
			t.Errorf("%s: cardTheme must change only the border", name)
		}
	}
}
