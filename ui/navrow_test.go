package ui

import (
	"testing"

	"github.com/go-widgets/toolkit"
)

// navPitch returns the device-pixel height of one sidebar row, read from the
// list's own hit test: the first widget-local y that falls in row 1.
func navPitch(t *testing.T, r *rig) int {
	t.Helper()
	for y := 0; y < 1000; y++ {
		if r.s.nav.IndexAt(0, y) == 1 {
			return y
		}
	}
	t.Fatal("nav has no second row")
	return 0
}

// TestNavRowPitchScalesOnce pins the sidebar row to navRowH logical pixels:
// ListBox.RowHeight is logical and the list scales it itself, so assigning an
// already-scaled value doubled the row at a pixel ratio above 1.
func TestNavRowPitchScalesOnce(t *testing.T) {
	for _, ratio := range []float64{1, 2} {
		old := toolkit.MetricScale()
		t.Cleanup(func() { toolkit.SetMetricScale(old) })
		r := newRig(t)
		r.s.SetPixelRatio(ratio)
		w, h := r.s.Resize(int(1280*ratio), int(800*ratio))
		r.buf = make([]byte, 4*w*h)
		r.frame()
		if got, want := navPitch(t, r), int(navRowH*ratio); got != want {
			t.Errorf("ratio %g: nav row pitch = %d device px, want %d", ratio, got, want)
		}
	}
}

// TestNavRowPitchBuiltAtRatio builds the scene with the metric scale already
// above 1, so the assignment in build is the only one that decides the pitch.
func TestNavRowPitchBuiltAtRatio(t *testing.T) {
	old := toolkit.MetricScale()
	t.Cleanup(func() { toolkit.SetMetricScale(old) })
	toolkit.SetMetricScale(2)
	r := newRig(t)
	if got, want := r.s.nav.RowHeight, int(navRowH); got != want {
		t.Errorf("nav.RowHeight = %d, want the logical %d", got, want)
	}
	w, h := r.s.Resize(2*1280, 2*800)
	r.buf = make([]byte, 4*w*h)
	r.frame()
	if got, want := navPitch(t, r), 2*navRowH; got != want {
		t.Errorf("nav row pitch = %d device px, want %d", got, want)
	}
}
