package host

import "github.com/go-widgets/toolkit"

// ThemeKey is the localStorage key the chosen theme mode is kept under.
const ThemeKey = "wctr.theme"

// Store is the small key-value store the choice is kept in: the page's
// localStorage on the web host (theme_js.go), a map in tests.
type Store interface {
	// Get returns the value under key; ok is false when there is none (or the
	// store cannot be read: a private window, a blocked storage).
	Get(key string) (value string, ok bool)
	// Set keeps value under key; a store that refuses (full, blocked) drops it:
	// the choice then holds for the session only.
	Set(key, value string)
}

// LoadThemeMode reads the kept theme mode. Anything missing or not one of
// "system", "light", "dark" is the default, system: a stored value is
// untrusted input.
func LoadThemeMode(s Store) toolkit.ThemeMode {
	v, ok := s.Get(ThemeKey)
	if !ok {
		return toolkit.ThemeSystem
	}
	m, ok := toolkit.ParseThemeMode(v)
	if !ok {
		return toolkit.ThemeSystem
	}
	return m
}

// SaveThemeMode keeps m.
func SaveThemeMode(s Store, m toolkit.ThemeMode) { s.Set(ThemeKey, m.String()) }
