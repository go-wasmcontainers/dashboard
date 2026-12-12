package ui

import (
	"testing"

	"github.com/go-wasmcontainers/dashboard/vm"
)

// The page chrome (margins, card padding, gaps) takes room from the content
// card; the views' fixed-size rows must still fit inside it at the window
// sizes people use (1024 wide, 1366x768 minus the browser's chrome).

func TestContainersToolbarFitsAt1024(t *testing.T) {
	r := newRig(t)
	r.s.Resize(1024, 700)
	c := r.s.content()
	if b := r.s.cShell.Bounds(); b.X+b.W > c.X+c.W {
		t.Fatalf("Shell button ends at %d, content ends at %d", b.X+b.W, c.X+c.W)
	}
}

func TestRunFormFitsAt650(t *testing.T) {
	r := newRig(t)
	r.s.app.View.Set(vm.ViewImages)
	r.s.openPanel(panelRun)
	r.s.Resize(1280, 650)
	c := r.s.content()
	if g := r.s.runGo.Bounds(); g.Y+g.H > c.Y+c.H {
		t.Fatalf("Run button ends at %d, content ends at %d", g.Y+g.H, c.Y+c.H)
	}
}
