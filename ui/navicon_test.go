package ui

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// The nav icon is handed a u(18) square, centred vertically in its row, not the
// row-high square (which drew the glyph 32 wide instead of 18).
func TestNavIconIsASquareOfIconSizeCentredInTheRow(t *testing.T) {
	var got []toolkit.Rect
	old := navDrawer
	navDrawer = func(string) func(painter.Painter, toolkit.Rect, toolkit.RGBA) {
		return func(_ painter.Painter, r toolkit.Rect, _ toolkit.RGBA) { got = append(got, r) }
	}
	defer func() { navDrawer = old }()

	const w, h = 200, 100
	p := painter.NewPixelPainter(make([]byte, w*h*4), w, h)
	rc := toolkit.Rect{X: 10, Y: 20, W: 160, H: u(navRowH)}
	navItem(p, nil, rc, 0, "Containers", false, toolkit.RGBA{})

	if len(got) != 1 {
		t.Fatalf("drawer called %d times, want 1", len(got))
	}
	r, sz := got[0], u(18)
	if r.W != sz || r.H != sz {
		t.Fatalf("icon box %dx%d, want %dx%d", r.W, r.H, sz, sz)
	}
	if r.Y != rc.Y+(rc.H-sz)/2 {
		t.Fatalf("icon Y %d, want %d (centred in the row)", r.Y, rc.Y+(rc.H-sz)/2)
	}
	if r.X != rc.X+u(8) {
		t.Fatalf("icon X %d, want %d", r.X, rc.X+u(8))
	}
}
