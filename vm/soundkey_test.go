package vm

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-wasmcontainers/engine/api"
)

// TestAudioKeyBound: MaxAudioKey is the page's own bound. web/audio.js of
// go-wasmcontainers/playground (5c0f4c0a831bf36a918fb6f253308dab95c196b3)
// refuses a container whose length is over 256; change both together. The 256
// here is a constant copied from there, not a comparison with the page: a
// change in the page alone does not turn this test red.
func TestAudioKeyBound(t *testing.T) {
	if MaxAudioKey != 256 {
		t.Fatalf("MaxAudioKey = %d, the page's cap is 256", MaxAudioKey)
	}
	for name, c := range map[string]struct {
		key  string
		want bool
	}{
		"empty":                   {"", false},
		"a container ID":          {strings.Repeat("a", 64), true},
		"at the bound":            {strings.Repeat("a", 256), true},
		"over":                    {strings.Repeat("a", 257), false},
		"two bytes, one unit":     {strings.Repeat("é", 256), true},
		"two units a rune":        {strings.Repeat("😀", 128), true},
		"two units a rune, over":  {strings.Repeat("😀", 128) + "a", false},
		"invalid UTF-8":           {"a\xff", false},
		"replacement of a mangle": {"a�", false},
	} {
		if got := ValidAudioKey(c.key); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestAudioKeysAreNotShortened: two streams whose IDs share their first 64
// characters stay two containers, and a key over the bound is neither a stream
// nor a level.
func TestAudioKeysAreNotShortened(t *testing.T) {
	s := newSound()
	var sent []string
	s.SetAudio(func(c string, _ float64, _ bool) bool { sent = append(sent, c); return true })
	a, b := strings.Repeat("x", 70)+"a", strings.Repeat("x", 70)+"b"
	long := strings.Repeat("y", MaxAudioKey+1)
	s.SetActive([]string{a, long})
	if !s.Active(a) || s.Active(b) || s.Active(long) || !slices.Equal(s.ActiveIDs(), []string{a}) {
		t.Fatalf("active: %q", s.ActiveIDs())
	}
	s.ToggleMute(long)
	if _, muted := s.Level(long); muted || len(sent) != 0 || !strings.HasPrefix(s.Refused.Get(), "sound: ") {
		t.Fatalf("over the bound: muted %v, sent %q, refused %q", muted, sent, s.Refused.Get())
	}
	s.ToggleMute(a)
	if _, muted := s.Level(a); !muted || !slices.Equal(sent, []string{a}) || s.Refused.Get() != "" {
		t.Fatalf("within the bound: muted %v, sent %q, refused %q", muted, sent, s.Refused.Get())
	}
}

// TestPaneKeyIsTheContainersKey: a pane's sound is keyed by the container as
// the engine gave it, so two that share their first 64 characters are two.
func TestPaneKeyIsTheContainersKey(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	var sent []string
	a.Surfaces.SetAudio(func(c string, _ float64, _ bool) bool { sent = append(sent, c); return true })
	x, y := strings.Repeat("x", 70)+"a", strings.Repeat("x", 70)+"b"
	a.Surfaces.Open(1, x, 1, 10, 10)
	a.Surfaces.Open(2, y, 2, 10, 10)
	a.Surfaces.ToggleMute(1)
	r2, _ := a.Surfaces.Find(2)
	_, m := a.Sound.Level(x)
	if r2.Muted || !m || !slices.Equal(sent, []string{x}) {
		t.Errorf("pane 2 muted %v, graph muted %v, page got %q", r2.Muted, m, sent)
	}
}

// TestPaneOwnerIsShownClean: the key is kept as given, what is shown is not.
func TestPaneOwnerIsShownClean(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	for id, c := range map[uint32]string{1: "a\x1b[2J\u202eb", 2: "\u202e\u200b", 3: strings.Repeat("z", 1000)} {
		a.Surfaces.Open(id, c, 7, 10, 10)
	}
	for id, want := range map[uint32]string{1: "a\ufffd[2Jb — surface 1", 2: "pid 7 — surface 2", 3: "zzzzzzzzzzzz — surface 3"} {
		if r, _ := a.Surfaces.Find(id); r.Title != want {
			t.Errorf("surface %d: title %q, want %q", id, r.Title, want)
		}
	}
}

// TestPaneOwnerIsTheListedContainer: a pane's key is raw, a row's ID cleaned;
// the pane still takes the name of its own container.
func TestPaneOwnerIsTheListedContainer(t *testing.T) {
	long := strings.Repeat("l", 200)
	changed := "\u200b" + strings.Repeat("c", 64)
	full := strings.Repeat("f", 64)
	a := NewApp(nil, nil, func(f func()) { f() })
	a.Containers.apply([]api.ContainerSummary{
		{ID: "", Names: []string{"/nameless"}},
		{ID: full, Names: []string{"/full"}},
		{ID: long, Names: []string{"/long"}},
		{ID: changed, Names: []string{"/changed"}},
	}, time.Now())
	for i, c := range []struct{ container, want string }{
		{"", "pid 7"},
		{full, "full"},
		{full[:12], "full"},
		{long, "long"},
		{changed, "changed"},
	} {
		id := uint32(i + 1)
		a.Surfaces.Open(id, c.container, 7, 10, 10)
		want := fmt.Sprintf("%s — surface %d", c.want, id)
		if r, _ := a.Surfaces.Find(id); r.Title != want {
			t.Errorf("container %q: title %q, want %q", c.container, r.Title, want)
		}
	}
}

// TestPaneSoundRefusalIsShown: a level a pane could not set is said, and only
// then; a pane with no container says nothing of another's refusal.
func TestPaneSoundRefusalIsShown(t *testing.T) {
	a := NewApp(nil, nil, func(f func()) { f() })
	take := true
	a.Surfaces.SetAudio(func(string, float64, bool) bool { return take })
	a.Surfaces.Open(1, "c1", 1, 10, 10)
	a.Surfaces.Open(2, "", 2, 10, 10)
	a.Surfaces.ToggleMute(1)
	if e := a.Error.Get(); e != "" {
		t.Fatalf("taken: error %q", e)
	}
	take = false
	for name, press := range map[string]func(id uint32){
		"mute":   a.Surfaces.ToggleMute,
		"step":   func(id uint32) { a.Surfaces.StepVolume(id, -VolumeStep) },
		"volume": func(id uint32) { a.Surfaces.SetVolume(id, 10) },
	} {
		a.Error.Set("")
		press(1)
		if e := a.Error.Get(); !strings.HasPrefix(e, "sound: the page refused") {
			t.Errorf("%s: error %q", name, e)
		}
		a.Error.Set("")
		press(2)
		if e := a.Error.Get(); e != "" {
			t.Errorf("%s on a pane with no container: error %q", name, e)
		}
	}
}
