package ui

import (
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
