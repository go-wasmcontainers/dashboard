package ui

import (
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// The systems family's gradient (go-wasmcontainers/brand): #22CCE2 -> #0079A8.
var (
	brandLight = toolkit.RGB(0x22, 0xCC, 0xE2)
	brandDeep  = toolkit.RGB(0x00, 0x79, 0xA8)
)

// Light is the light theme: the deep end of the brand gradient as accent
// (4.9:1 on white, for focus rings and selection). Border is dark enough to
// delimit panels and tables: at least 3:1 against every ground it sits on
// (WCAG 2.2 SC 1.4.11, non-text contrast; asserted in theme_test.go).
func Light() *toolkit.Theme {
	t := toolkit.Slate(brandDeep, false)
	t.Border = toolkit.RGB(0x6B, 0x72, 0x80)
	return t
}

// Dark is the dark theme: the light end of the gradient as accent, and a
// border light enough for the same 3:1.
func Dark() *toolkit.Theme {
	t := toolkit.Slate(brandDeep, true)
	t.Accent = brandLight // a focus ring and selection that read on the dark ground
	t.Border = toolkit.RGB(0x8A, 0x93, 0xA0)
	// The selected row, a primary button: white on the light accent was about
	// 2:1; the dark ground's own ink reads on it (asserted in theme_test.go).
	t.Extra["OnAccent"] = termBG
	return t
}

// Family is the dashboard's theme in its two variants: what the viewer's
// system / light / dark choice (toolkit.ThemeManager) picks between. Like
// agentscope's, it is toolkit.Slate on the brand, so the page is the same
// slate ground with white cards.
var Family = toolkit.ThemeFamily{Name: "wctr", Light: Light, Dark: Dark}

// StateColor is the badge colour of a container state.
func StateColor(state string, exitCode int, exited bool) (toolkit.RGBA, bool) {
	switch state {
	case "running":
		return toolkit.RGB(0x2E, 0x9E, 0x5B), true
	case "exited", "dead":
		if exited && exitCode != 0 {
			return toolkit.RGB(0xC6, 0x3B, 0x3B), true
		}
		return toolkit.RGB(0x7A, 0x82, 0x8C), true
	case "created":
		return brandDeep, true
	case "paused", "restarting", "removing":
		return toolkit.RGB(0xD0, 0x8C, 0x1C), true
	}
	return toolkit.RGBA{}, false
}

// termDefaults are the terminal's own colours (dark in both themes, as a
// console reads best).
var (
	termFG = toolkit.RGB(0xE6, 0xE1, 0xCF)
	termBG = toolkit.RGB(0x0F, 0x14, 0x19)
)

// termPage is a notebook page that draws in the terminal's own colours while
// the notebook's tab strip keeps the app theme: handing the whole notebook the
// terminal theme drew the inactive tab labels in the terminal's light ink over
// the light SurfaceAlt strip (about 1.3:1) whenever Logs or Shell was shown.
type termPage struct{ toolkit.Widget }

func (t termPage) Draw(p painter.Painter, th *toolkit.Theme) { t.Widget.Draw(p, termTheme(th)) }

// termTheme is the theme a terminal draws with: its default colours, the
// brand accent for selection.
func termTheme(base *toolkit.Theme) *toolkit.Theme {
	t := *base
	t.OnSurface, t.Surface = termFG, termBG
	return &t
}

// cardTheme is th with the cards' own outline: the soft Slate border agentscope
// draws round its cards. Light and Dark keep the heavier Border so table edges
// meet 3:1 (WCAG 1.4.11); a card is a grouping, not a control, and the page
// ground beside it already tells it apart.
func cardTheme(th *toolkit.Theme, dark bool) *toolkit.Theme {
	t := *th
	t.Border = toolkit.Slate(brandDeep, dark).Border
	return &t
}
