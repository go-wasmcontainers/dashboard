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
	r.pickTheme(1) // system -> dark
	r.s.SetSystemDark(false)
	if !r.s.dark || r.s.themeDD.Current() != "dark" {
		t.Fatalf("an explicit dark must hold against the system: dark %v, dropdown %q", r.s.dark, r.s.themeDD.Current())
	}
}

// pickTheme opens the header's theme dropdown with a click and clicks its
// i-th option (system, dark, light), as a viewer does.
func (r *rig) pickTheme(i int) {
	r.t.Helper()
	b := r.s.themeDD.Bounds()
	r.s.Click(b.X+2, b.Y+2)
	r.s.Release(b.X+2, b.Y+2)
	if !r.s.themeDD.PopoverOpen() {
		r.t.Fatal("a click on the theme control did not open its list")
	}
	pb := r.s.themeDD.PopoverBounds()
	y := pb.Y + i*pb.H/len(r.s.themeDD.Options) + 2
	r.s.Click(pb.X+2, y)
	r.s.Release(pb.X+2, y)
}

// The theme control is a dropdown that lists the three modes, system first,
// shows the current one and picks any of them directly; the list is drawn
// over the page while open and closes on a pick or a click elsewhere.
func TestThemeDropDown(t *testing.T) {
	r := newRig(t)
	dd := r.s.themeDD
	if got := dd.Options; len(got) != 3 || got[0] != "system" || got[1] != "dark" || got[2] != "light" {
		t.Fatalf("options %v, want system, dark, light", got)
	}
	if dd.Current() != "system" {
		t.Fatalf("current %q, want system", dd.Current())
	}
	var saved []toolkit.ThemeMode
	r.s.OnThemeMode(func(m toolkit.ThemeMode) { saved = append(saved, m) })
	r.pickTheme(2) // light, directly
	if r.s.ThemeMode() != toolkit.ThemeLight || dd.Current() != "light" || dd.PopoverOpen() {
		t.Fatalf("after picking light: mode %v current %q open %v", r.s.ThemeMode(), dd.Current(), dd.PopoverOpen())
	}
	r.pickTheme(1)
	if r.s.ThemeMode() != toolkit.ThemeDark || !r.s.dark {
		t.Fatal("picking dark did not switch to dark")
	}
	if len(saved) != 2 || saved[0] != toolkit.ThemeLight || saved[1] != toolkit.ThemeDark {
		t.Fatalf("the host was told %v, want light then dark", saved)
	}
	// Open, the list is on the frame: its rows differ from the closed frame.
	r.frame()
	closed := append([]byte(nil), r.buf...)
	b := dd.Bounds()
	r.s.Click(b.X+2, b.Y+2)
	r.frame()
	pb := dd.PopoverBounds()
	i := 4 * ((pb.Y+pb.H/3+3)*r.s.w + pb.X + 3) // inside the current row, in the accent
	if string(r.buf[i:i+4]) == string(closed[i:i+4]) {
		t.Fatal("the open list is not drawn over the page")
	}
	// A click elsewhere closes it and changes nothing.
	r.s.Click(2, 2)
	if dd.PopoverOpen() || r.s.ThemeMode() != toolkit.ThemeDark {
		t.Fatal("a click elsewhere must close the list and keep the mode")
	}
}

// Only a commit is kept. A list opened with the mouse and dismissed with Escape
// (the toolkit's own Escape would restore a selection only a key-open saved,
// i.e. system) leaves the choice alone, and so do arrows, Tab and a click
// elsewhere; Enter and a click on a row commit.
func TestThemeDismissalKeepsTheChoice(t *testing.T) {
	r := newRig(t)
	dd := r.s.themeDD
	var saved []toolkit.ThemeMode
	r.s.OnThemeMode(func(m toolkit.ThemeMode) { saved = append(saved, m) })
	r.pickTheme(1) // dark, kept
	if len(saved) != 1 || saved[0] != toolkit.ThemeDark {
		t.Fatalf("saved %v, want [dark]", saved)
	}
	open := func() {
		b := dd.Bounds()
		r.s.Click(b.X+2, b.Y+2)
		if !dd.PopoverOpen() {
			t.Fatal("the list did not open")
		}
	}
	check := func(what string) {
		t.Helper()
		if r.s.ThemeMode() != toolkit.ThemeDark || dd.Current() != "dark" || dd.PopoverOpen() || len(saved) != 1 {
			t.Fatalf("%s: mode %v current %q open %v saved %v; want dark kept, nothing written", what, r.s.ThemeMode(), dd.Current(), dd.PopoverOpen(), saved)
		}
	}
	open() // by mouse
	r.s.KeyDown("Escape")
	check("mouse-open + Escape")
	open()
	r.s.KeyDown("Tab")
	check("mouse-open + Tab")
	r.s.setFocus(dd)
	r.s.KeyDown("ArrowDown") // key-open
	r.s.KeyDown("ArrowDown") // light, shown but not kept
	if r.s.ThemeMode() != toolkit.ThemeLight || len(saved) != 1 {
		t.Fatalf("arrows: mode %v saved %v, want light shown, nothing written", r.s.ThemeMode(), saved)
	}
	r.s.KeyDown("Escape")
	check("arrows + Escape")
	r.s.KeyDown("ArrowDown")
	r.s.KeyDown("ArrowUp")
	r.s.Click(2, 2)
	check("arrows + click elsewhere")
	r.s.KeyDown("ArrowDown")
	r.s.KeyDown("ArrowDown") // light
	r.s.KeyDown("Enter")
	if len(saved) != 2 || saved[1] != toolkit.ThemeLight || r.s.ThemeMode() != toolkit.ThemeLight || dd.PopoverOpen() {
		t.Fatalf("Enter: mode %v saved %v, want light kept", r.s.ThemeMode(), saved)
	}
}

// SetThemeMode (the host's restored choice) applies without telling the host
// back, and the control shows it.
func TestSetThemeModeIsSilent(t *testing.T) {
	r := newRig(t)
	n := 0
	r.s.OnThemeMode(func(toolkit.ThemeMode) { n++ })
	r.s.SetThemeMode(toolkit.ThemeDark)
	if !r.s.dark || r.s.themeDD.Current() != "dark" || n != 0 {
		t.Fatalf("restore: dark %v current %q host calls %d", r.s.dark, r.s.themeDD.Current(), n)
	}
	r.pickTheme(2)
	if n != 1 {
		t.Fatalf("a pick after a restore told the host %d times, want 1", n)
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

// The cards are painted, and the title takes the brand ink of the theme in
// force: inside the body card the pixel is the card ground, in the gutter
// between cards the page ground, in light and in dark.
func TestCardsPaintedAndInkFollowTheme(t *testing.T) {
	r := newRig(t)
	for _, dark := range []bool{false, true} {
		r.s.SetSystemDark(dark)
		r.frame()
		r.frame()
		th := Light()
		if dark {
			th = Dark()
		}
		if r.s.title.Ink != th.Extra["brand_ink"] {
			t.Fatalf("dark=%v: title ink %v, want the theme's brand ink %v", dark, r.s.title.Ink, th.Extra["brand_ink"])
		}
		px := func(x, y int) toolkit.RGBA {
			i := 4 * (y*r.s.w + x)
			return toolkit.RGB(r.buf[i], r.buf[i+1], r.buf[i+2])
		}
		b := r.s.bodyCard.Bounds()
		if got := px(b.X+b.W/2, b.Y+b.H-4); got == th.Background {
			t.Fatalf("dark=%v: the body card is not painted (page ground inside it)", dark)
		}
		if got := px(2, 2); got != th.Background {
			t.Fatalf("dark=%v: the margin pixel is %v, want the page ground %v", dark, got, th.Background)
		}
	}
}
