package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/dashboard/vm"
)

// TestTerminalWelcomeOneRow: at 1280x800 the Terminal view is far wider than
// 80 columns, so the welcome sentence must sit on one row. It used to be
// written while the widget was still 80x24 (before the first layout fitted
// the grid) and was never reflowed.
func TestTerminalWelcomeOneRow(t *testing.T) {
	r := newRig(t)
	r.app.View.Set(vm.ViewTerminal)
	r.frame()
	cols, _ := r.s.term.Screen().Size()
	if cols <= 100 {
		t.Fatalf("grid is %d columns, want a fitted grid wider than 100", cols)
	}
	const sentence = "wctr in the dashboard: WebAssembly containers, same engine as the views. Type help; Tab completes."
	for _, row := range strings.Split(r.s.Probe().Terminal, "\n") {
		if strings.Contains(row, sentence) {
			return
		}
	}
	t.Fatalf("welcome sentence is not on a single row (grid %d cols):\n%s", cols, r.s.Probe().Terminal)
}

// TestTerminalShowsActionsMadeBeforeFirstOpen: an action made in another view
// before the Terminal view is first opened (the session attaches at its first
// layout) still shows in the terminal.
func TestTerminalShowsActionsMadeBeforeFirstOpen(t *testing.T) {
	r := newRig(t)
	r.app.Do("wctr stop web", func(context.Context) error { return nil })
	r.app.View.Set(vm.ViewTerminal)
	r.frame()
	r.until("the action in the terminal", func(p Probe) bool {
		return strings.Contains(p.Terminal, "# dashboard: wctr stop web")
	})
}

// TestTerminalSessionBoundOnce: every layout of the Terminal view runs
// bindTerm; only the first may attach the session, or the greeting would be
// written again at each frame.
func TestTerminalSessionBoundOnce(t *testing.T) {
	r := newRig(t)
	r.app.View.Set(vm.ViewTerminal)
	r.frame()
	r.s.bindTerm()
	r.s.bindTerm()
	r.frame()
	if n := strings.Count(r.s.Probe().Terminal, "wctr in the dashboard"); n != 1 {
		t.Fatalf("greeting written %d times, want once:\n%s", n, r.s.Probe().Terminal)
	}
	// Bind replaces the terminal's callbacks: a second bind would take back
	// a hook installed after the first one.
	hits := 0
	r.s.term.OnResize = func(int, int) { hits++ }
	r.s.bindTerm()
	r.s.term.OnResize(100, 30)
	if hits != 1 {
		t.Fatalf("a second bindTerm replaced the terminal's OnResize (hook called %d times, want 1)", hits)
	}
}
