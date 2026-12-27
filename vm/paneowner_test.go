package vm

import (
	"fmt"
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
	// 5 has its invisible rune past the short ID, which alone says "one".
	for id, c := range map[uint32]string{1: one, 2: two, 3: "\u200b" + one, 4: "\u200b" + two, 5: two[:20] + "\u200b" + two[20:]} {
		a.Surfaces.Open(id, c, 7, 10, 10)
	}
	for id, want := range map[uint32]string{1: "one — surface 1", 2: "two — surface 2", 3: "one — surface 3", 4: "two — surface 4", 5: "two — surface 5"} {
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

// TestPaneOverBoundKeySaysWhy: a pane whose key is too long shows no level,
// and its controls say why; a level that takes afterwards ends the line.
func TestPaneOverBoundKeySaysWhy(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	a.Surfaces.SetAudio(func(string, float64, bool) bool { return true })
	a.Surfaces.Open(1, strings.Repeat("z", MaxAudioKey+1), 7, 10, 10)
	a.Surfaces.Open(2, "c2", 7, 10, 10)
	if r, _ := a.Surfaces.Find(1); !r.NoSound || r.Volume != 0 || r.Muted {
		t.Errorf("over-bound pane: %+v", r)
	}
	if r, _ := a.Surfaces.Find(2); r.NoSound || r.Volume != 100 {
		t.Errorf("ordinary pane: %+v", r)
	}
	want := "sound: this pane's container key is over 256 UTF-16 units, so it has no level to set"
	for name, press := range map[string]func(){
		"mute":   func() { a.Surfaces.ToggleMute(1) },
		"step":   func() { a.Surfaces.StepVolume(1, VolumeStep) },
		"volume": func() { a.Surfaces.SetVolume(1, 50) },
	} {
		press()
		if e := a.Error.Get(); e != want {
			t.Errorf("%s: error %q", name, e)
		}
		a.Surfaces.ToggleMute(2)
		if e := a.Error.Get(); e != "" {
			t.Errorf("%s: not cleared: %q", name, e)
		}
	}
}

// TestPaneOwnerOfAHiddenRow: the search box hides rows from the table, not
// from the panes, and a full-length key names its own container or none.
func TestPaneOwnerOfAHiddenRow(t *testing.T) {
	one := "abcdefabcdef" + strings.Repeat("1", 52)
	two := "abcdefabcdef" + strings.Repeat("2", 52)
	a := NewApp(nil, nil, func(f func()) { f() })
	list := []api.ContainerSummary{
		{ID: one, Names: []string{"/one"}},
		{ID: two, Names: []string{"/two"}},
	}
	a.Containers.apply(list, time.Now())
	a.Containers.Search.Set("one")
	a.Surfaces.Open(1, two, 7, 10, 10)
	a.Surfaces.Open(2, "sha256:"+two[:12], 7, 10, 10)
	title := func(id uint32, want string) {
		t.Helper()
		if r, _ := a.Surfaces.Find(id); r.Title != want {
			t.Errorf("surface %d: title %q, want %q", id, r.Title, want)
		}
	}
	title(1, "two — surface 1")
	title(2, "one — surface 2")
	a.Containers.apply(list[:1], time.Now())
	a.Surfaces.publish()
	title(1, "abcdefabcdef — surface 1")
	title(2, "one — surface 2")
}

// TestPaneOwnerSkipsARowWithNothingToShow: neither a row with no ID nor one
// whose ID is only the digest's prefix names a pane with nothing to show.
func TestPaneOwnerSkipsARowWithNothingToShow(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	a.Containers.apply([]api.ContainerSummary{
		{ID: "", Names: []string{"/nameless"}},
		{ID: "sha256:", Names: []string{"/prefix"}},
	}, time.Now())
	for id, c := range map[uint32]string{1: "", 2: "\u200b\u202e"} {
		a.Surfaces.Open(id, c, 7, 10, 10)
		want := fmt.Sprintf("pid 7 — surface %d", id)
		if r, _ := a.Surfaces.Find(id); r.Title != want {
			t.Errorf("container %q: title %q, want %q", c, r.Title, want)
		}
	}
	// Not even to the key that is the row's ID as it stands.
	a.Surfaces.Open(3, "sha256:", 7, 10, 10)
	if r, _ := a.Surfaces.Find(3); strings.Contains(r.Title, "prefix") {
		t.Errorf("container %q: title %q", "sha256:", r.Title)
	}
}

// TestPaneOwnerAllocations: looking for a pane's row costs the same however
// many rows there are.
func TestPaneOwnerAllocations(t *testing.T) {
	cost := func(rows int, key string) float64 {
		a := NewApp(nil, nil, func(f func()) { f() })
		list := make([]api.ContainerSummary, rows)
		for i := range list {
			list[i] = api.ContainerSummary{ID: fmt.Sprintf("%064x", i), Names: []string{"/n"}}
		}
		a.Containers.apply(list, time.Now())
		sf := &surface{container: key}
		return testing.AllocsPerRun(100, func() { a.Surfaces.owner(sf) })
	}
	for _, key := range []string{strings.Repeat("f", 64), "ffffffffffff"} {
		if few, many := cost(2, key), cost(2000, key); few != many {
			t.Errorf("key %q: %v allocations for 2 rows, %v for 2000", key, few, many)
		}
	}
}

// TestPaneOwnerExactID: the row whose ID is the key, byte for byte, is the
// pane's, whatever cleaning the key would make of it. apply cleans every ID, so
// the row is set here directly.
func TestPaneOwnerExactID(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	key := strings.Repeat("a", containerIDLen) + "\u200b"
	a.Containers.all = []ContainerRow{{ID: key, Name: "exact"}}
	a.Surfaces.Open(1, key, 7, 10, 10)
	if r, _ := a.Surfaces.Find(1); r.Title != "exact — surface 1" {
		t.Errorf("title %q", r.Title)
	}
}
