//go:build js && wasm

package host

import (
	"syscall/js"

	"github.com/go-widgets/toolkit"

	"github.com/go-wasmcontainers/dashboard/ui"
)

// localStore is window.localStorage as a Store. Access throws in a window that
// blocks storage (SecurityError), so every call is guarded: a failure is an
// absent value or a dropped write, never a crash before the first frame.
type localStore struct{ g js.Value }

func (l localStore) Get(key string) (v string, ok bool) {
	defer func() {
		if recover() != nil {
			v, ok = "", false
		}
	}()
	st := l.g.Get("localStorage")
	if st.IsUndefined() || st.IsNull() {
		return "", false
	}
	r := st.Call("getItem", key)
	if r.IsNull() || r.IsUndefined() {
		return "", false
	}
	return r.String(), true
}

func (l localStore) Set(key, value string) {
	defer func() { _ = recover() }()
	if st := l.g.Get("localStorage"); !st.IsUndefined() && !st.IsNull() {
		st.Call("setItem", key, value)
	}
}

// ConnectThemeMode restores the kept theme mode into the scene and keeps each
// mode the viewer picks from then on. Call it right after ui.New, before the
// first frame is drawn (webcanvas.Run), so a dark choice never flashes light.
func ConnectThemeMode(g js.Value, scene *ui.Scene) {
	st := localStore{g}
	scene.SetThemeMode(LoadThemeMode(st))
	scene.OnThemeMode(func(m toolkit.ThemeMode) { SaveThemeMode(st, m) })
}
