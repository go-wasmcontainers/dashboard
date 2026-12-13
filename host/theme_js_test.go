//go:build js && wasm

package host

import (
	"syscall/js"
	"testing"

	"github.com/go-widgets/toolkit"
)

// A window whose storage is blocked throws on the property read itself; the
// store must answer "nothing kept" and drop writes, not end the program.
func TestBlockedLocalStorage(t *testing.T) {
	g := js.Global().Call("eval", `({ get localStorage() { throw new Error("SecurityError"); } })`)
	st := localStore{g}
	if got := LoadThemeMode(st); got != toolkit.ThemeSystem {
		t.Fatalf("blocked storage: %v, want system", got)
	}
	SaveThemeMode(st, toolkit.ThemeDark) // must not end the program
}
