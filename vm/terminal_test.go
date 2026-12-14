package vm

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/engine/api"
	"github.com/go-wasmcontainers/engine/cli"
	"github.com/go-wasmcontainers/engine/cli/lineedit"
	"github.com/go-widgets/toolkit/vt"
	"github.com/spf13/cobra"
)

// termRig is a terminal attached to a vt screen.
type termRig struct {
	*harness
	s      *vt.Screen
	clears int
}

func newTermRig(t *testing.T) *termRig {
	r := &termRig{harness: newHarness(t), s: vt.New(80, 12, 200)}
	return r
}

func (r *termRig) attach() {
	r.app.Terminal.Attach(func(out string) { r.s.WriteString(out) }, func() {
		r.clears++
		r.s.WriteString("\x1b[H\x1b[2J")
	})
}

func (r *termRig) text() string { return r.s.Text(vt.Pos{}, vt.Pos{Line: r.s.Lines(), Col: 80}) }

func (r *termRig) line() string {
	_, y, _ := r.s.Cursor()
	l := r.s.ScrollbackLen() + y
	return r.s.Text(vt.Pos{Line: l}, vt.Pos{Line: l, Col: 79})
}

// typeWait types in and waits until the screen shows want.
func (r *termRig) typeWait(in, want string) {
	r.t.Helper()
	r.app.Terminal.Input(in)
	r.until(want, func() bool { return strings.Contains(r.text(), want) })
}

// The dashboard's terminal through its public API: the session itself
// (queue, pending writes, races between a note and a command) is
// go-widgets/shellterm's and tested there.
func TestTerminal(t *testing.T) {
	r := newTermRig(t)
	term := r.app.Terminal
	term.note("before attach: shown after the greeting, once")
	r.attach()
	r.attach() // greets once
	r.until("the note made before the attach", func() bool { return strings.Contains(r.text(), "# dashboard: before attach") })
	if !strings.HasPrefix(r.text(), "wctr in the dashboard") || strings.Count(r.text(), "in the dashboard: Web") != 1 || strings.Count(r.text(), "before attach") != 1 {
		t.Fatalf("greeting = %q", r.text())
	}
	r.typeWait("wctr ps\r", "no shell attached")

	sh := &recShell{}
	term.SetShell(sh, lineedit.WctrCompleter(cli.Options{}, Builtins))
	term.Resize(80)
	r.typeWait("wctr images\r", "ran wctr images")
	r.until("prompt back", func() bool { return !term.Running.Get() && r.line() == "$" })
	// History survives SetShell; Up recalls.
	term.SetShell(sh, nil)
	r.typeWait("\x1b[A", "$ wctr images")
	r.typeWait("\x03", "^C")
	r.until("prompt after ^C", func() bool { return r.line() == "$" })
	sh.code = 3
	r.typeWait("wctr ps\r", "[exit status 3]")
	sh.code, sh.clear = 0, true
	r.app.Terminal.Input("clear\r")
	r.until("cleared", func() bool { return r.clears == 1 && !term.Running.Get() })
	sh.clear = false
	r.app.Terminal.Input("\x0c")
	r.until("Ctrl-L", func() bool { return r.clears == 2 })
	r.typeWait("   \r", "$")
	// Completion lists candidates above the prompt.
	term.SetShell(sh, lineedit.WctrCompleter(cli.Options{}, Builtins))
	r.typeWait("\t\t", "clear")
	r.typeWait("\x15", "$")

	// A running command gets Ctrl-C only.
	sh.block = make(chan struct{})
	r.app.Terminal.Input("wctr logs -f clock\r")
	r.until("running", func() bool { return term.Running.Get() })
	term.note("wctr rm web") // not while a command runs
	r.app.Terminal.Input("xyz\x03")
	r.until("interrupted", func() bool { return !term.Running.Get() })
	r.settle()
	if strings.Contains(r.text(), "xyz") || strings.Contains(r.text(), "dashboard: wctr rm web") {
		t.Errorf("keys reached a running command:\n%s", r.text())
	}
	sh.block = nil

	// Dashboard actions show above the prompt, cleaned.
	term.note("wctr rm \x1b[31mweb")
	r.until("note", func() bool { return strings.Contains(r.text(), "# dashboard: wctr rm �[31mweb") })
	term.ShowActions.Set(false)
	term.note("wctr rm hidden")
	if strings.Contains(r.text(), "hidden") {
		t.Error("note shown while off")
	}
}

// Notes made before the attach are bounded: the oldest give way.
func TestTerminalPendingNotesBounded(t *testing.T) {
	r := newTermRig(t)
	term := r.app.Terminal
	for i := 0; i < maxPendingNotes+5; i++ {
		term.note("n" + strconv.Itoa(i))
	}
	if len(term.pending) != maxPendingNotes {
		t.Fatalf("pending = %d, want %d", len(term.pending), maxPendingNotes)
	}
	if !strings.Contains(term.pending[0], "n5") || !strings.Contains(term.pending[maxPendingNotes-1], "n"+strconv.Itoa(maxPendingNotes+4)) {
		t.Errorf("kept %q .. %q, want the latest", term.pending[0], term.pending[maxPendingNotes-1])
	}
}

func TestWctrShell(t *testing.T) {
	sh := WctrShell{Root: func() *cobra.Command {
		return cli.RootCmd(cli.Options{Version: "t", Client: func(string) (*api.Client, error) {
			return api.NewClientWith(&http.Client{Transport: failRT{}}, "http://engine"), nil
		}})
	}}
	run := func(line string) (string, int, bool) {
		var b bytes.Buffer
		code, clear := sh.Run(context.Background(), line, &b)
		return b.String(), code, clear
	}
	if out, code, _ := run("wctr --help"); code != 0 || !strings.Contains(out, "Usage:") {
		t.Errorf("help: %d %q", code, out)
	}
	if out, code, _ := run("wctr ps"); code == 0 || !strings.Contains(out, "cannot connect") {
		t.Errorf("ps: %d %q", code, out)
	}
	if _, code, clear := run("clear"); code != 0 || !clear {
		t.Error("clear")
	}
	if out, _, _ := run("help"); !strings.Contains(out, "wctr") {
		t.Error("help")
	}
	if out, code, _ := run("ls -l"); code != 127 || !strings.Contains(out, "ls: command not found") {
		t.Errorf("ls: %d %q", code, out)
	}
	if _, code, _ := run(`wctr "x`); code != 2 {
		t.Error("syntax error")
	}
	if _, code, _ := run("  "); code != 0 {
		t.Error("empty")
	}
}

type failRT struct{}

func (failRT) RoundTrip(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded }

// Notes made before the attach and replayed by it reach the screen in the
// order they were made (shellterm.Session.Note keeps order from v0.1.3).
func TestTerminalReplaysNotesInOrder(t *testing.T) {
	r := newTermRig(t)
	const n = 100
	for i := 0; i < n; i++ {
		r.app.Terminal.note("note-" + strconv.Itoa(1000+i))
	}
	r.attach()
	r.until("last note", func() bool { return strings.Contains(r.text(), "note-"+strconv.Itoa(1000+n-1)) })
	txt, last := r.text(), -1
	for i := 0; i < n; i++ {
		at := strings.Index(txt, "note-"+strconv.Itoa(1000+i))
		if at < 0 {
			t.Fatalf("note %d missing", i)
		}
		if at < last {
			t.Fatalf("note %d came out before note %d", i, i-1)
		}
		last = at
	}
}
