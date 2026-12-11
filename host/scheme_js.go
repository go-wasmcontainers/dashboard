//go:build js && wasm

package host

import (
	"syscall/js"

	"github.com/go-widgets/mvvm"

	"github.com/go-wasmcontainers/dashboard/ui"
)

// ConnectColorScheme feeds the scene the page's light/dark preference
// (prefers-color-scheme), now and on every change, as agentscope's web host
// does: with the theme choice on "system" the scene follows the browser.
func ConnectColorScheme(g js.Value, q *mvvm.Queue, scene *ui.Scene) {
	mq := g.Call("matchMedia", "(prefers-color-scheme: dark)")
	follow := func() {
		dark := mq.Get("matches").Bool()
		q.Post(func() { scene.SetSystemDark(dark) })
	}
	mq.Call("addEventListener", "change", js.FuncOf(func(js.Value, []js.Value) any { follow(); return nil }))
	follow()
}
