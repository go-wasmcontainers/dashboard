package ui

import (
	"testing"

	"github.com/go-widgets/toolkit"
)

// The scene starts on "system" and follows the page's preference, as
// agentscope does; an explicit choice stops following it.
func TestSceneFollowsSystemTheme(t *testing.T) {
	r := newRig(t)
	if r.s.themes.Mode() != toolkit.ThemeSystem || r.s.dark {
		t.Fatalf("start: mode %v dark %v, want system, light", r.s.themes.Mode(), r.s.dark)
	}
	r.s.SetSystemDark(true)
	if !r.s.dark || r.s.theme.Background != Dark().Background {
		t.Fatal("system dark did not switch the scene to the dark theme")
	}
	r.s.SetSystemDark(false)
	if r.s.dark {
		t.Fatal("system light did not switch back")
	}
	r.s.cycleTheme() // system -> dark
	r.s.SetSystemDark(false)
	if !r.s.dark || r.s.themeBtn.Label().Get() != "Theme: dark" {
		t.Fatalf("an explicit dark must hold against the system: dark %v, button %q", r.s.dark, r.s.themeBtn.Label().Get())
	}
}

// The page is cards over the Slate ground: the header, the navigation and the
// content are laid out as cards, none of them overlapping.
func TestPageIsCards(t *testing.T) {
	r := newRig(t)
	h, sd, b := r.s.headCard.Bounds(), r.s.sideCard.Bounds(), r.s.bodyCard.Bounds()
	if h.H == 0 || sd.H == 0 || b.H == 0 {
		t.Fatalf("a card has no size: %v %v %v", h, sd, b)
	}
	if h.Y+h.H > sd.Y || sd.X+sd.W > b.X {
		t.Fatalf("cards overlap: header %v side %v body %v", h, sd, b)
	}
	if !r.s.headCard.Card || r.s.title.Ink != r.s.theme.Extra["brand_ink"] {
		t.Fatal("the header is not a card with the brand ink title")
	}
}
