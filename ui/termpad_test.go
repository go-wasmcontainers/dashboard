package ui

import (
	"testing"

	"github.com/go-widgets/toolkit"

	"github.com/go-wasmcontainers/dashboard/vm"
)

// firstInk returns the offset, from the widget's top-left corner, of the first
// pixel in buf (w pixels wide) that differs from the widget's background.
func firstInk(buf []byte, w int, b toolkit.Rect) (x, y int) {
	bgi := 4 * (b.Y*w + b.X + 1)
	x, y = 1<<30, 1<<30
	for py := b.Y; py < b.Y+b.H; py++ {
		for px := b.X; px < b.X+b.W; px++ {
			i := 4 * (py*w + px)
			if buf[i] != buf[bgi] || buf[i+1] != buf[bgi+1] || buf[i+2] != buf[bgi+2] {
				x, y = min(x, px-b.X), min(y, py-b.Y)
			}
		}
	}
	return x, y
}

// TestTerminalPaddingDefault pins the padding the Terminal view relies on:
// 8 logical pixels, visible in the dark theme as well as the light one.
func TestTerminalPaddingDefault(t *testing.T) {
	if toolkit.DefaultTerminalPadding != 8 {
		t.Fatalf("DefaultTerminalPadding = %d, want 8", toolkit.DefaultTerminalPadding)
	}
}

// TestTerminalViewPadding pins the Terminal view's grid to its bounds and the
// first ink to the toolkit's padding: the grid is fitted (cols = usable width
// / cell width) and the text does not touch the dark rectangle's edges.
func TestTerminalViewPadding(t *testing.T) {
	r := newRig(t)
	r.app.View.Set(vm.ViewTerminal)
	r.frame()
	b := r.s.term.Bounds()
	cw := r.s.term.CellWidth()
	pad := toolkit.Scaled(toolkit.DefaultTerminalPadding)
	cols, _ := r.s.term.Screen().Size()
	if cw <= 0 || cols != (b.W-2*pad)/cw {
		t.Errorf("cols=%d want %d", cols, (b.W-2*pad)/max(cw, 1))
	}
	x, y := firstInk(r.buf, 1280, b)
	t.Logf("bounds=%+v cell=%dx%d pad=%d first ink at +%d,+%d", b, cw, r.s.term.CellHeight(), pad, x, y)
	if x < pad || y < pad {
		t.Errorf("ink at +%d,+%d, want >= %d", x, y, pad)
	}
}

// TestTerminalViewPaddingRatio2 is the same at a pixel ratio of 2 (a retina
// display, in the order the page applies it: ratio, then resize): the gap
// doubles to 16 device pixels.
func TestTerminalViewPaddingRatio2(t *testing.T) {
	r := newRig(t)
	old := toolkit.MetricScale()
	t.Cleanup(func() { toolkit.SetMetricScale(old) })
	r.s.SetPixelRatio(2)
	r.app.View.Set(vm.ViewTerminal)
	w, h := r.s.Resize(2560, 1600)
	r.buf = make([]byte, 4*w*h)
	r.frame()
	b := r.s.term.Bounds()
	cw := r.s.term.CellWidth()
	pad := toolkit.Scaled(toolkit.DefaultTerminalPadding)
	if pad != 16 {
		t.Fatalf("pad = %d device px at ratio 2, want 16", pad)
	}
	cols, _ := r.s.term.Screen().Size()
	if cw <= 0 || cols != (b.W-2*pad)/cw {
		t.Errorf("cols=%d want %d", cols, (b.W-2*pad)/max(cw, 1))
	}
	x, y := firstInk(r.buf, w, b)
	t.Logf("bounds=%+v cell=%dx%d first ink at +%d,+%d", b, cw, r.s.term.CellHeight(), x, y)
	if x < pad || y < pad {
		t.Errorf("ink at +%d,+%d, want >= %d", x, y, pad)
	}
}

// TestTerminalViewPaddingSwitchLater: the view is selected after a first
// frame of another view; the grid is still fitted inside the padding.
func TestTerminalViewPaddingSwitchLater(t *testing.T) {
	r := newRig(t)
	r.frame()
	r.app.View.Set(vm.ViewTerminal)
	r.frame()
	b := r.s.term.Bounds()
	pad := toolkit.Scaled(toolkit.DefaultTerminalPadding)
	cols, _ := r.s.term.Screen().Size()
	if cw := r.s.term.CellWidth(); cw <= 0 || cols != (b.W-2*pad)/cw {
		t.Errorf("cols=%d want %d", cols, (b.W-2*pad)/max(cw, 1))
	}
}

// TestLogsPadding: the Logs terminal gets the same gap.
func TestLogsPadding(t *testing.T) {
	r := newRig(t)
	r.frame()
	b := r.s.logs.Bounds()
	if b.W == 0 {
		t.Skip("the logs terminal is not laid out in the default view")
	}
	pad := toolkit.Scaled(toolkit.DefaultTerminalPadding)
	cols, _ := r.s.logs.Screen().Size()
	if cw := r.s.logs.CellWidth(); cw <= 0 || cols != (b.W-2*pad)/cw {
		t.Errorf("logs cols=%d want %d", cols, (b.W-2*pad)/max(cw, 1))
	}
}
