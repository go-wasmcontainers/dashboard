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
		n := 0
		for y := d.Y; y < d.Y+u(20) && y < r.s.h; y++ {
			for x := d.X; x < d.X+d.W && x < r.s.w; x++ {
				o := (y*r.s.w + x) * 4
				if r.buf[o] == termFG.R && r.buf[o+1] == termFG.G && r.buf[o+2] == termFG.B {
					n++
				}
			}
		}
		if n > 0 {
			t.Errorf("%s active: %d pixels of the tab strip are in the terminal's ink, want 0", name, n)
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
