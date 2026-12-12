package ui

import (
	"testing"

	"github.com/go-widgets/toolkit"

	"github.com/go-wasmcontainers/dashboard/vm"
)

// Every content widget of every view stays inside the content card at the
// window sizes people use (a probe first written by a reviewer).
func TestEveryViewFitsTheContentCard(t *testing.T) {
	sizes := [][2]int{{1024, 650}, {1024, 700}, {1280, 650}, {1366, 680}}
	type cfg struct{ v, panel int }
	var cfgs []cfg
	for v := 0; v < vm.NumViews; v++ {
		cfgs = append(cfgs, cfg{v, panelNone})
	}
	cfgs = append(cfgs, cfg{vm.ViewImages, panelPull}, cfg{vm.ViewImages, panelRun})
	for _, sz := range sizes {
		for _, c := range cfgs {
			r := newRig(t)
			r.s.app.View.Set(c.v)
			r.s.Resize(sz[0], sz[1])
			if c.panel != panelNone {
				r.s.openPanel(c.panel)
			}
			r.s.layout()
			ct := r.s.content()
			skip := map[toolkit.Widget]bool{r.s.nav: true, r.s.themeBtn: true, r.s.title: true, r.s.version: true, r.s.hint: true, r.s.errLabel: true, r.s.status: true}
			for _, w := range append(r.s.widgets(), r.s.visible()...) {
				if skip[w] {
					continue
				}
				b := w.Bounds()
				if b.W == 0 || b.H == 0 {
					continue
				}
				if b.X < ct.X || b.Y < ct.Y || b.X+b.W > ct.X+ct.W || b.Y+b.H > ct.Y+ct.H {
					t.Errorf("%dx%d view %s panel %d: %T %v outside content %v", sz[0], sz[1], vm.ViewNames[c.v], c.panel, w, b, ct)
				}
			}
		}
	}
}
