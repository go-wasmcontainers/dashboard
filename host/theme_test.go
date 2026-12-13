package host

import (
	"testing"

	"github.com/go-widgets/toolkit"
)

type mapStore map[string]string

func (m mapStore) Get(k string) (string, bool) { v, ok := m[k]; return v, ok }
func (m mapStore) Set(k, v string)             { m[k] = v }

// Each mode survives a save and a load; nothing stored is the default.
func TestThemeModeRoundTrip(t *testing.T) {
	s := mapStore{}
	if got := LoadThemeMode(s); got != toolkit.ThemeSystem {
		t.Fatalf("empty store: %v, want system", got)
	}
	for _, m := range toolkit.ThemeModes {
		SaveThemeMode(s, m)
		if got := LoadThemeMode(s); got != m {
			t.Errorf("saved %v, loaded %v", m, got)
		}
	}
	if s[ThemeKey] != "system" {
		t.Errorf("stored %q, want the mode's name", s[ThemeKey])
	}
}

// A stored value is untrusted: whatever is not a mode is the default.
func TestThemeModeRefusesGarbage(t *testing.T) {
	for _, v := range []string{"", "Dark", "dark ", "sepia", "0", "\x00", string(make([]byte, 1<<16))} {
		if got := LoadThemeMode(mapStore{ThemeKey: v}); got != toolkit.ThemeSystem {
			t.Errorf("stored %.12q: loaded %v, want system", v, got)
		}
	}
}
