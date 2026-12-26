package vm

import (
	"strings"
	"testing"
	"time"

	"github.com/go-wasmcontainers/engine/api"
)

// TestPaneOwnerPrefersTheFullID: a full or cleaned match wins over an earlier
// row that only shares the short ID.
func TestPaneOwnerPrefersTheFullID(t *testing.T) {
	one := "abcdefabcdef" + strings.Repeat("1", 52)
	two := "abcdefabcdef" + strings.Repeat("2", 52)
	a := NewApp(nil, nil, func(f func()) { f() })
	a.Containers.apply([]api.ContainerSummary{
		{ID: one, Names: []string{"/one"}},
		{ID: two, Names: []string{"/two"}},
	}, time.Now())
	for id, c := range map[uint32]string{1: one, 2: two, 3: "\u200b" + one, 4: "\u200b" + two} {
		a.Surfaces.Open(id, c, 7, 10, 10)
	}
	for id, want := range map[uint32]string{1: "one — surface 1", 2: "two — surface 2", 3: "one — surface 3", 4: "two — surface 4"} {
		if r, _ := a.Surfaces.Find(id); r.Title != want {
			t.Errorf("surface %d: title %q, want %q", id, r.Title, want)
		}
	}
}

// TestPaneOwnerInvisibleKey: a key with nothing to show is not the container
// listed with no ID.
func TestPaneOwnerInvisibleKey(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	a.Containers.apply([]api.ContainerSummary{{ID: "", Names: []string{"/nameless"}}}, time.Now())
	a.Surfaces.Open(1, "\u200b\u202e", 7, 10, 10)
	if r, _ := a.Surfaces.Find(1); r.Title != "pid 7 — surface 1" {
		t.Errorf("title %q", r.Title)
	}
}

// TestPaneKeyIsBounded: a pane keeps no key over the page's bound.
func TestPaneKeyIsBounded(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	at, over := strings.Repeat("😀", 128), strings.Repeat("\u200b", MaxAudioKey+1)
	a.Surfaces.Open(1, at, 7, 10, 10)
	a.Surfaces.Open(2, over, 7, 10, 10)
	a.Surfaces.Open(3, strings.Repeat("😀", 128)+"a", 7, 10, 10)
	for id, want := range map[uint32]string{1: at, 2: "", 3: ""} {
		if got := a.Surfaces.container(id); got != want {
			t.Errorf("surface %d: key of %d bytes, want %d", id, len(got), len(want))
		}
	}
}

// TestPaneSoundRefusalIsCleared: the refusal leaves the error line once a
// level takes, and no other error does.
func TestPaneSoundRefusalIsCleared(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	take := false
	a.Surfaces.SetAudio(func(string, float64, bool) bool { return take })
	a.Surfaces.Open(1, "c1", 1, 10, 10)
	refuse := func() {
		take = false
		a.Surfaces.ToggleMute(1)
		if e := a.Error.Get(); !strings.HasPrefix(e, "sound: ") {
			t.Fatalf("refusal not said: %q", e)
		}
		take = true
	}
	for name, retry := range map[string]func(){
		"pane":  func() { a.Surfaces.ToggleMute(1) },
		"graph": func() { a.Sound.SetMuted([]string{"c1"}, true) },
	} {
		refuse()
		retry()
		if e := a.Error.Get(); e != "" {
			t.Errorf("%s retry: error %q", name, e)
		}
	}
	refuse()
	a.Error.Set("disk full")
	a.Surfaces.ToggleMute(1)
	if e := a.Error.Get(); e != "disk full" {
		t.Errorf("unrelated error: %q", e)
	}
	refuse()
	said := a.Error.Get()
	take = false
	a.Sound.ToggleMute("another")
	if e := a.Error.Get(); e != said {
		t.Errorf("a second refusal cleared the line: %q", e)
	}
}
