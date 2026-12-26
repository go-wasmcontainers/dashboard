package vm

import (
	"slices"
	"strings"
	"testing"
)

// TestAudioKeyBound: MaxAudioKey is the page's own bound. web/audio.js of
// go-wasmcontainers/playground (5c0f4c0a831bf36a918fb6f253308dab95c196b3)
// refuses a container whose length is over 256; change both together.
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
