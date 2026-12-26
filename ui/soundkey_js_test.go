//go:build js && wasm

package ui_test

import (
	"context"
	"slices"
	"strings"
	"syscall/js"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/go-widgets/mvvm"

	"github.com/go-wasmcontainers/engine/api"

	"github.com/go-wasmcontainers/dashboard/engine"
	"github.com/go-wasmcontainers/dashboard/host"
	"github.com/go-wasmcontainers/dashboard/ui"
	"github.com/go-wasmcontainers/dashboard/vm"
)

// listed is an engine that only lists containers, with the given IDs (a real
// engine cannot be had under js/wasm, and its IDs are all 64 characters).
type listed struct {
	engine.Engine
	ids []string
}

func (listed) Version(context.Context) (api.SystemVersion, error)  { return api.SystemVersion{}, nil }
func (listed) Images(context.Context) ([]api.ImageSummary, error)  { return nil, nil }
func (listed) Volumes(context.Context) ([]engine.Volume, error)    { return nil, nil }
func (listed) Networks(context.Context) ([]engine.Network, error)  { return nil, nil }
func (listed) DiskUsage(context.Context) (engine.DiskUsage, error) { return engine.DiskUsage{}, nil }

func (l listed) Containers(context.Context, bool) (out []api.ContainerSummary, err error) {
	for i, id := range l.ids {
		out = append(out, api.ContainerSummary{ID: id, Names: []string{"/c" + string(rune('a'+i))}, State: "running"})
	}
	return out, nil
}

// TestSoundKeysThroughPage: from the labels the page reports to the speaker on
// the graph, and from a click on it to the page's audio graph, a key longer
// than 64 characters is kept whole and one over the page's bound is not taken.
func TestSoundKeysThroughPage(t *testing.T) {
	ids := []string{
		strings.Repeat("a", 64),        // a real container ID
		strings.Repeat("b", 100),       // over 64
		strings.Repeat("é", 129),       // 258 bytes, 129 units: the page takes it
		strings.Repeat("c", 256),       // at the bound
		strings.Repeat("d", 257),       // over it
		strings.Repeat("😀", 128) + "e", // 129 runes, 257 units: over it
	}
	const taken = 4 // the first four

	// The page: its audio graph refuses as web/audio.js does.
	g := js.Global()
	var sent []string
	refuse := js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(utf16.Encode([]rune(a[0].String()))) > 256 { // a JS string's length
			return false
		}
		sent = append(sent, a[0].String())
		return true
	})
	audio := g.Get("Object").New()
	audio.Set("setContainer", refuse)
	g.Set("wctrAudio", audio)
	worker := g.Get("Object").New()
	nothing := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	worker.Set("postMessage", nothing)
	var message js.Value // the engine worker's listener
	worker.Set("addEventListener", js.FuncOf(func(_ js.Value, a []js.Value) any {
		message = a[1]
		return nil
	}))

	q := mvvm.NewQueue(nil)
	app := vm.NewApp(listed{ids: ids}, nil, q.Post)
	s := ui.New(app, q, 1280, 800)
	host.ConnectTopology(g, app, q)
	host.ConnectSurfaces(worker, app, q, s)
	app.Refresh()
	for deadline := time.Now().Add(20 * time.Second); app.Containers.Rows.Len() < len(ids); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d containers listed", app.Containers.Rows.Len())
		}
		q.Drain()
	}

	labels := make([]any, len(ids))
	for i, id := range ids {
		labels[i] = id
	}
	g.Call("__wctrSoundActive", js.ValueOf(labels))
	q.Drain()

	for i, id := range ids {
		node := "c:" + id
		on, ok := s.SoundToggle(node)
		if ok != (i < taken) || ok && !on {
			t.Errorf("container %d: speaker %v on %v", i, ok, on)
			continue
		}
		sent = nil
		if ok {
			s.Speak(node)
		} else {
			app.Sound.SetMuted([]string{id}, true)
		}
		q.Drain()
		_, muted := app.Sound.Level(id)
		on, _ = s.SoundToggle(node)
		switch {
		case i < taken && (!muted || on || !slices.Equal(sent, []string{id})):
			t.Errorf("container %d: muted %v, speaker on %v, page got %d calls", i, muted, on, len(sent))
		case i >= taken && (muted || len(sent) != 0 || app.Sound.Refused.Get() == ""):
			t.Errorf("container %d over the bound: muted %v, page got %d calls, refused %q", i, muted, len(sent), app.Sound.Refused.Get())
		}
	}

	// A surface pane of each, opened as the engine worker posts it: it shows
	// the level the graph set, and its Mute reaches the page with the same key.
	for i, id := range ids[:taken] {
		surface := uint32(i + 1)
		message.Invoke(js.ValueOf(map[string]any{"data": map[string]any{
			"t": "surface", "op": "open", "surface": surface, "container": id, "pid": 1, "width": 10, "height": 10}}))
		q.Drain()
		before, ok := app.Surfaces.Find(surface)
		sent = nil
		app.Surfaces.ToggleMute(surface)
		after, _ := app.Surfaces.Find(surface)
		if _, muted := app.Sound.Level(id); !ok || !before.Muted || after.Muted || muted || !slices.Equal(sent, []string{id}) {
			t.Errorf("pane %d: muted %v then %v, graph %v, page got %d calls", i, before.Muted, after.Muted, muted, len(sent))
		}
	}
}
