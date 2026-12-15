package ui

import (
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/webcanvas"

	"github.com/go-wasmcontainers/dashboard/vm"
)

type rect = toolkit.Rect

// Size implements webcanvas.App.
func (s *Scene) Size() (int, int) { return s.w, s.h }

// u converts a layout length in logical pixels to device pixels at the
// toolkit's metric scale (the display's pixel ratio).
func u(v int) int { return toolkit.Scaled(v) }

// Resize implements webcanvas.Resizer: the scene fills the canvas (device
// pixels), at least minW x minH logical pixels.
func (s *Scene) Resize(w, h int) (int, int) {
	s.w, s.h = max(w, u(minW)), max(h, u(minH))
	s.layout()
	s.dirty, s.full = true, true
	return s.w, s.h
}

// SetPixelRatio implements webcanvas.PixelRatioAware: the scene renders at
// the display's device pixels. Every toolkit metric and the OpenType text
// scale with the ratio (toolkit.SetMetricScale), and the terminals' monospace
// face is re-rendered at its size × ratio.
func (s *Scene) SetPixelRatio(r float64) {
	if r == toolkit.MetricScale() {
		return
	}
	toolkit.SetMetricScale(r)
	f := monoFace(r)
	s.term.Font, s.logs.Font = f, f
	s.nav.RowHeight = navRowH // logical: ListBox scales it itself
	s.dirty, s.full = true, true
}

// RepaintWith implements webcanvas.RepaintAware.
func (s *Scene) RepaintWith(request func()) { s.repaint = request }

// Modifiers implements webcanvas.ModifierAware.
func (s *Scene) Modifiers(m webcanvas.Modifiers) { s.mods = m }

// row lays widgets left to right in r, each with its width in logical
// pixels (0: a share of the rest).
func row(r rect, items ...any) {
	g := u(gap)
	x := r.X
	rest := r.W
	fixed := 0
	flex := 0
	for i := 1; i < len(items); i += 2 {
		if w := items[i].(int); w > 0 {
			fixed += u(w) + g
		} else {
			flex++
		}
	}
	if flex > 0 {
		rest = max((r.W-fixed)/flex-g, u(40))
	}
	for i := 0; i < len(items); i += 2 {
		w := u(items[i+1].(int))
		if w == 0 {
			w = rest
		}
		items[i].(toolkit.Widget).SetBounds(rect{X: x, Y: r.Y, W: w, H: r.H})
		x += w + g
	}
}

// slot is a place in a card: the toolkit's Frame insets its child, and the
// slot's Bounds are what the scene's own widgets are then laid out in. It draws
// nothing.
type slot struct{ toolkit.Base }

func (slot) Draw(painter.Painter, *toolkit.Theme) {}
func (slot) OnEvent(toolkit.Event)                {}

// buildPage makes the page's frame: the header card, the navigation and content
// cards, the footer and the status bar, in toolkit containers (VBox, HBox,
// Padding, Frame) that do the arithmetic.
func (s *Scene) buildPage() {
	s.headSlot, s.sideSlot, s.bodySlot, s.footSlot = &slot{}, &slot{}, &slot{}, &slot{}
	s.headCard, s.sideCard, s.bodyCard = card(s.headSlot), card(s.sideSlot), card(s.bodySlot)
	s.midRow = toolkit.NewHBox()
	s.midRow.AddFixed(s.sideCard, u(sideW))
	s.midRow.AddFlex(s.bodyCard, 1)
	s.midRow.Spacing = u(gap)
	s.pageCol = toolkit.NewVBox()
	s.pageCol.Spacing = u(gap)
	s.pageCol.AddFixed(s.headCard, u(headerH))
	s.pageCol.AddFlex(s.midRow, 1)
	s.pageCol.AddFixed(s.footSlot, u(footerH))
	s.pageCol.AddFixed(s.status, u(statusH)) // inside the margin, as agentscope's
	s.rootCol = toolkit.NewVBox()
	s.rootCol.AddFlex(toolkit.NewPadding(s.pageCol, margin), 1)
}

// splitHeight is the height of the first of two stacked areas sharing r with
// the given weights, from a toolkit VBox.
func (s *Scene) splitHeight(r rect, first, second int) int {
	a, b := &slot{}, &slot{}
	col := toolkit.NewVBox()
	col.Spacing = u(gap)
	col.AddFlex(a, first)
	col.AddFlex(b, second)
	col.SetBounds(r)
	return a.Bounds().H
}

// content is the area of the content card.
func (s *Scene) content() rect { return s.bodySlot.Bounds() }

func (s *Scene) layout() {
	if s.w == 0 {
		return
	}
	s.buildPage() // the fixed sizes are device pixels: rebuilt for the pixel ratio
	g := u(gap)
	s.rootCol.SetBounds(rect{W: s.w, H: s.h})
	row(s.headSlot.Bounds(), s.logo, logoW, s.title, 300, s.version, 0, s.themeDD, 130)
	c := s.content()
	s.nav.SetBounds(s.sideSlot.Bounds())
	row(s.footSlot.Bounds(), s.hint, 0, s.errLabel, 0)
	bar := rect{X: c.X, Y: c.Y, W: c.W, H: u(toolbarH)}
	body := rect{X: c.X, Y: c.Y + u(toolbarH) + g, W: c.W, H: c.H - u(toolbarH) - g}
	line, field := u(22), u(26)
	switch s.app.View.Get() {
	case vm.ViewContainers:
		row(bar, s.cSearch, 126, s.cAll, 140, s.cStart, 80, s.cStop, 80, s.cRestart, 90, s.cRemove, 90, s.cShell, 110)
		th := body.H * 45 / 100
		s.cTable.SetBounds(rect{X: body.X, Y: body.Y, W: body.W, H: th})
		dy := body.Y + th + g
		row(rect{X: body.X, Y: dy, W: body.W, H: line}, s.dTitle, 0, s.dState, 420, s.dFollow, 90)
		s.detail.SetBounds(rect{X: body.X, Y: dy + line + g, W: body.W, H: body.Y + body.H - dy - line - g})
	case vm.ViewImages:
		row(bar, s.iSearch, 220, s.iPull, 80, s.iRun, 80, s.iRemove, 90, s.iForce, 80)
		th := body.H
		if s.panel != panelNone {
			th = s.splitHeight(body, 1, 3) // the table yields to the open panel
		}
		s.iTable.SetBounds(rect{X: body.X, Y: body.Y, W: body.W, H: th})
		p := rect{X: body.X, Y: body.Y + th + g, W: body.W, H: body.H - th - g}
		row(rect{X: p.X, Y: p.Y, W: p.W, H: field}, s.panelTitle, 0, s.panelClose, 80)
		y := p.Y + field + g
		switch s.panel {
		case panelPull:
			row(rect{X: p.X, Y: y, W: p.W, H: field}, s.pullRef, 0, s.pullGo, 80)
			s.pullLog.SetBounds(rect{X: p.X, Y: y + field + g, W: p.W, H: p.Y + p.H - y - field - g})
		case panelRun:
			for i, e := range s.runFields {
				row(rect{X: p.X, Y: y, W: p.W / 2, H: u(24)}, s.runLabels[i], 100, e, 0)
				y += u(28)
			}
			row(rect{X: p.X, Y: y, W: p.W / 2, H: u(24)}, s.runRm, 0, s.runGo, 80)
			s.runLine.SetBounds(rect{X: p.X + p.W/2 + g, Y: p.Y + field + g, W: p.W/2 - g, H: line})
			s.runErr.SetBounds(rect{X: p.X + p.W/2 + g, Y: p.Y + field + 2*g + line, W: p.W/2 - g, H: line})
		}
	case vm.ViewVolumes:
		row(bar, s.vName, 200, s.vCreate, 80, s.vRemove, 90, s.vForce, 80, s.vPrune, 80, s.vAll, 120, s.vNotice, 0)
		s.vMsg.SetBounds(rect{X: body.X, Y: body.Y, W: body.W, H: line})
		th := (body.H - line - g) * 55 / 100
		s.vTable.SetBounds(rect{X: body.X, Y: body.Y + line + g, W: body.W, H: th})
		iy := body.Y + line + 2*g + th
		s.vInspect.SetBounds(rect{X: body.X, Y: iy, W: body.W, H: body.Y + body.H - iy})
	case vm.ViewNetworks:
		s.layoutNetworks(bar, body)
	case vm.ViewTopology:
		s.layoutTopology(bar, body)
	case vm.ViewTerminal:
		s.term.SetBounds(c)
		s.bindTerm()
	case vm.ViewSurfaces:
		s.layoutSurfaces(c)
	}
}

// widgets are the interactive widgets of what is shown, in focus order.
func (s *Scene) widgets() []toolkit.Widget {
	out := []toolkit.Widget{s.nav}
	switch s.app.View.Get() {
	case vm.ViewContainers:
		out = append(out, s.cSearch, s.cAll, s.cStart, s.cStop, s.cRestart, s.cRemove, s.cShell, s.cTable, s.dFollow, s.detail)
	case vm.ViewImages:
		out = append(out, s.iSearch, s.iPull, s.iRun, s.iRemove, s.iForce, s.iTable)
		switch s.panel {
		case panelPull:
			out = append(out, s.pullRef, s.pullGo, s.pullLog, s.panelClose)
		case panelRun:
			for _, e := range s.runFields {
				out = append(out, e)
			}
			out = append(out, s.runRm, s.runGo, s.panelClose)
		}
	case vm.ViewVolumes:
		out = append(out, s.vName, s.vCreate, s.vRemove, s.vForce, s.vPrune, s.vAll, s.vTable, s.vInspect)
	case vm.ViewNetworks:
		out = append(out, s.networkWidgets()...)
	case vm.ViewTopology:
		out = append(out, s.topologyWidgets()...)
	case vm.ViewTerminal:
		out = append(out, s.term)
	case vm.ViewSurfaces:
		out = append(out, s.surfaceWidgets()...)
	}
	return append(out, s.themeDD)
}

// visible are the display-only widgets drawn with the interactive ones.
func (s *Scene) visible() []toolkit.Widget {
	out := []toolkit.Widget{s.title, s.version, s.hint, s.errLabel, s.status}
	switch s.app.View.Get() {
	case vm.ViewContainers:
		out = append(out, s.dTitle, s.dState)
	case vm.ViewImages:
		if s.panel != panelNone {
			out = append(out, s.panelTitle)
		}
		if s.panel == panelRun {
			for _, l := range s.runLabels {
				out = append(out, l)
			}
			out = append(out, s.runLine, s.runErr)
		}
	case vm.ViewVolumes:
		out = append(out, s.vMsg, s.vNotice)
	case vm.ViewNetworks:
		out = append(out, s.networkLabels()...)
	case vm.ViewTopology:
		out = append(out, s.topologyLabels()...)
	case vm.ViewSurfaces:
		out = append(out, s.surfaceLabels()...)
	}
	return out
}

// fillBackground sets every pixel of the RGBA buffer to c: the first pixel, then
// the filled part copied over the rest, doubling. A pixel-by-pixel loop was
// 4.4 ms a frame at 1280x800 in Chrome's wasm (CPU profile of the pane lane,
// go-wasmcontainers/playground#63): 24.8 % of the page's main thread, which the
// engine's guest waits on in present; the doubling copies are memmoves.
func fillBackground(buf []byte, c toolkit.RGBA) {
	if len(buf) < 4 {
		return
	}
	buf[0], buf[1], buf[2], buf[3] = c.R, c.G, c.B, c.A
	for n := 4; n < len(buf); n *= 2 {
		copy(buf[n:], buf[:n])
	}
}

// Draw implements webcanvas.App: it first runs the work the viewmodels
// posted (results from the engine), then paints the whole scene.
func (s *Scene) Draw(buf []byte) {
	s.q.Drain()
	s.clearDamage()
	s.drawWhole(buf)
}

// clearDamage forgets what was owed to the frame being drawn.
func (s *Scene) clearDamage() {
	s.dirty, s.full, s.unscoped = false, false, false
	s.dmg = s.dmg[:0]
}

// drawWhole paints the whole scene into buf.
func (s *Scene) drawWhole(buf []byte) {
	fillBackground(buf, s.theme.Background)
	s.paint(painter.NewPixelPainter(buf, s.w, s.h), nil)
}

// DrawDamaged implements webcanvas.DamageDrawer: it paints only what changed
// since the last frame into buf, which holds that frame, and returns where. It
// first runs the work the viewmodels posted, as Draw does. Then:
//
//   - the scene says nothing changed (a frame asked for by a guest's new image,
//     or a pointer move over a pane): nothing is painted and nothing returned;
//   - widgets said where they changed (a label's text, a list's items, a
//     terminal's output, the status bar): each place is painted again, confined
//     to it by the painter's clip, and returned;
//   - anything else (a layout, a theme, a view, an input event): the whole scene
//     is painted and the rectangles that differ from the frame before are
//     returned, so an event that changed one button puts one button.
func (s *Scene) DrawDamaged(buf []byte) []webcanvas.Rect {
	s.q.Drain()
	whole := s.full || s.unscoped
	dmg := s.dmg
	s.clearDamage()
	canvas := rect{W: s.w, H: s.h}
	switch {
	case whole:
		if len(s.prev) != len(buf) {
			s.prev = make([]byte, len(buf))
		}
		copy(s.prev, buf)
		s.drawWhole(buf)
		return toolkit.DiffRects(buf, s.prev, s.w, s.h)
	case len(dmg) == 0:
		return nil
	}
	p := painter.NewPixelPainter(buf, s.w, s.h)
	var out []webcanvas.Rect
	for _, r := range mergeRects(dmg, canvas) {
		p.PushClip(r)
		p.FillRect(r, s.theme.Background)
		s.paint(p, &r)
		p.PopClip()
		out = append(out, r)
	}
	return out
}

// mergeRects confines rs to the canvas, drops the empty and the covered ones,
// and returns what is left.
func mergeRects(rs []rect, canvas rect) []rect {
	var in []rect
	for _, r := range rs {
		x0, y0 := max(r.X, canvas.X), max(r.Y, canvas.Y)
		x1, y1 := min(r.X+r.W, canvas.X+canvas.W), min(r.Y+r.H, canvas.Y+canvas.H)
		if x1 > x0 && y1 > y0 {
			in = append(in, rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
		}
	}
	var out []rect
next:
	for i, r := range in {
		for j, o := range in {
			if i != j && o.X <= r.X && o.Y <= r.Y && o.X+o.W >= r.X+r.W && o.Y+o.H >= r.Y+r.H && (o != r || j < i) {
				continue next
			}
		}
		out = append(out, r)
	}
	return out
}

// handled reports r, an input handler's answer, and notes that when it is true
// the scene changed in a way nobody said where.
func (s *Scene) handled(r bool) bool {
	if r {
		s.unscoped = true
	}
	return r
}

// reaches reports whether w, drawn in a frame that repaints only the part r,
// can put a pixel there: its bounds, with the room a focus ring, a scrollbar's
// edge or an anti-aliased glyph can overhang them, meet r. A nil r is the whole
// canvas.
func reaches(w toolkit.Widget, r *rect) bool {
	if r == nil {
		return true
	}
	b, m := w.Bounds(), u(16)
	return b.X-m < r.X+r.W && b.X+b.W+m > r.X && b.Y-m < r.Y+r.H && b.Y+b.H+m > r.Y
}

// paint draws everything over the background p already holds; with only set,
// the widgets that cannot reach it are not drawn (p's clip keeps the others
// inside it).
func (s *Scene) paint(p *painter.PixelPainter, only *rect) {
	// The cards: the header, the navigation and the content, over the page's
	// Slate ground.
	if s.cardTh == nil {
		s.cardTh = cardTheme(s.theme, s.dark)
	}
	ct := s.cardTh
	for _, c := range []*toolkit.Frame{s.headCard, s.sideCard, s.bodyCard} {
		if reaches(c, only) {
			c.Draw(p, ct)
		}
	}
	s.logo.Draw(p, s.theme)
	if s.app.View.Get() == vm.ViewSurfaces {
		s.drawSurfaceGrounds(p)
	}
	for _, w := range s.visible() {
		if reaches(w, only) {
			w.Draw(p, s.theme)
		}
	}
	for _, w := range s.widgets() {
		if !reaches(w, only) {
			continue
		}
		th := s.theme
		switch {
		case w == toolkit.Widget(s.term):
			th = termTheme(s.theme)
		}
		w.Draw(p, th)
	}
	// The theme list floats over the page: drawn last, as a toolkit.PopoverHost
	// would (the scene routes its own events, so it does that half itself).
	if s.themeDD.PopoverOpen() {
		s.themeDD.DrawPopover(p, s.theme)
	}
}

// Dirty reports whether something changed since the last Draw.
func (s *Scene) Dirty() bool { return s.dirty || s.q.Len() > 0 }

func (s *Scene) hit(x, y int) toolkit.Widget {
	for _, w := range s.widgets() {
		if w.HitTest(x, y) {
			return w
		}
	}
	return nil
}

func local(ev toolkit.Event, w toolkit.Widget) toolkit.Event {
	b := w.Bounds()
	ev.X -= b.X
	ev.Y -= b.Y
	return ev
}

func (s *Scene) event(kind toolkit.EventKind, x, y int) toolkit.Event {
	return toolkit.Event{Kind: kind, X: x, Y: y, Ctrl: s.mods.Ctrl, Shift: s.mods.Shift, Alt: s.mods.Alt, Meta: s.mods.Meta}
}

func (s *Scene) setFocus(w toolkit.Widget) {
	if f, ok := s.focus.(toolkit.Focusable); ok {
		f.SetFocused(false)
	}
	s.focus = w
	if f, ok := w.(toolkit.Focusable); ok {
		f.SetFocused(true)
	}
	if w != nil {
		s.paneFocus = nil // a widget takes the keys from a surface's guest
	}
}

// Click implements webcanvas.App. A press on a surface pane's frame area
// gives that pane the focus and goes to its guest (pointer-down).
func (s *Scene) Click(x, y int) bool { return s.handled(s.click(x, y)) }

func (s *Scene) click(x, y int) bool {
	defer s.pullSelection()
	if s.themeDD.PopoverOpen() { // an open theme list takes the click first
		if pb := s.themeDD.PopoverBounds(); x >= pb.X && x < pb.X+pb.W && y >= pb.Y && y < pb.Y+pb.H {
			s.themeDD.PopoverClick(x, y) // a row: chosen, and kept
		} else {
			s.dismissTheme() // elsewhere: closed, nothing chosen
		}
		return true
	}
	w := s.hit(x, y)
	if w == nil {
		if s.pointer(vm.PointerDown, x, y) {
			s.paneDrag = s.paneAt(x, y)
			return true
		}
		return false
	}
	s.setFocus(w)
	s.drag, s.dragBounds = w, w.Bounds()
	w.OnEvent(local(s.event(toolkit.EventClick, x, y), w))
	return true
}

// Move implements webcanvas.App: a drag while a button is held, else hover
// (which shows a hovered action's command line). Over a surface pane the
// move goes to its guest, coalesced to one per frame: it asks for a frame
// (RepaintWith coalesces) whose Layers sends the last one.
func (s *Scene) Move(x, y int) bool { return s.handled(s.move(x, y)) }

func (s *Scene) move(x, y int) bool {
	if s.locked {
		return false // the pointer has no position: MouseMotion has the movement
	}
	if s.drag == nil && s.pointer(vm.PointerMove, x, y) {
		if s.repaint != nil {
			s.repaint()
		}
		return false
	}
	if s.drag != nil {
		s.drag.OnEvent(local(s.event(toolkit.EventMouseDrag, x, y), s.drag))
		s.pullSelection()
		return true
	}
	b, _ := s.hit(x, y).(*toolkit.Button)
	if b == s.hover {
		return false
	}
	s.hover = b
	if b != nil {
		if line := s.buttonLine(b); line != "" {
			s.hint.Text().Set(line)
		}
	}
	return true
}

// Release implements webcanvas.App. A press that began on a surface pane
// ends there (pointer-up, dropped outside the frame).
func (s *Scene) Release(x, y int) bool { return s.handled(s.release(x, y)) }

func (s *Scene) release(x, y int) bool {
	defer s.pullSelection()
	if s.paneDrag != nil {
		s.paneDrag = nil
		s.pointer(vm.PointerUp, x, y)
		return true
	}
	if s.drag == nil {
		return false
	}
	s.drag.OnEvent(local(s.event(toolkit.EventMouseUp, x, y), s.drag))
	s.drag = nil
	return true
}

// Context implements webcanvas.App: a right click selects like a click.
func (s *Scene) Context(x, y int) bool { return s.Click(x, y) }

// Scroll implements webcanvas.Scroller.
func (s *Scene) Scroll(x, y, dx, dy int) bool { return s.handled(s.scroll(x, y, dx, dy)) }

func (s *Scene) scroll(x, y, dx, dy int) bool {
	w := s.hit(x, y)
	if w == nil {
		return false
	}
	ev := local(s.event(toolkit.EventScroll, x, y), w)
	ev.Delta, ev.DeltaX = dy, dx
	w.OnEvent(ev)
	return true
}

// Char implements webcanvas.App.
func (s *Scene) Char(c string) bool {
	if s.paneFocus != nil {
		return s.char(c) // the guest's: the scene is as it was
	}
	return s.handled(s.char(c))
}

func (s *Scene) char(c string) bool {
	if s.paneFocus != nil {
		s.key(vm.KeyDown, c)
		return true
	}
	t := s.keyTarget()
	if t == nil {
		return false
	}
	t.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: c, Alt: s.mods.Alt})
	return true
}

// KeyDown implements webcanvas.App. The terminal, when it has focus, gets
// every key it claims (Ctrl-C/D/L/R/W/U, arrows, Tab, ...) before any
// global shortcut; the shortcuts are F6 (next region), Tab / Shift-Tab
// (next / previous control) and Alt+1..7 (views). The shell's terminal,
// on the detail's Shell tab, counts as focused when the detail is. A
// surface pane with the focus is like a terminal: its guest gets every key
// but F6, which leaves it.
func (s *Scene) KeyDown(key string) bool {
	if s.paneFocus != nil {
		return s.keyDown(key) // the guest's, or F6 (which invalidates itself)
	}
	return s.handled(s.keyDown(key))
}

func (s *Scene) keyDown(key string) bool {
	defer s.pullSelection()
	ev := toolkit.Event{Kind: toolkit.EventKeyDown, Code: key, Ctrl: s.mods.Ctrl, Shift: s.mods.Shift, Alt: s.mods.Alt, Meta: s.mods.Meta}
	if s.paneFocus != nil {
		if key == "F6" {
			s.paneFocus = nil
			s.cycleFocus(!ev.Shift, true)
			s.invalidate()
			return true
		}
		s.key(vm.KeyDown, oneChar(key))
		return true
	}
	if t, ok := s.keyTarget().(*toolkit.Terminal); ok && t.ClaimsKey(ev) {
		t.OnEvent(ev)
		return true
	}
	if key == "Escape" && s.themeDD.PopoverOpen() {
		s.dismissTheme() // not the toolkit's Escape: it restores a selection only a key-open saved
		return true
	}
	if key == "Tab" {
		s.dismissTheme() // leaving the control closes its list
	}
	switch {
	case key == "F6":
		s.cycleFocus(!ev.Shift, true)
		return true
	case key == "Tab":
		s.cycleFocus(!ev.Shift, false)
		return true
	case ev.Alt && len(key) == 1 && key[0] >= '1' && key[0] < '1'+vm.NumViews:
		s.app.View.Set(int(key[0] - '1'))
		return true
	}
	t := s.keyTarget()
	if t == nil {
		return false
	}
	t.OnEvent(ev)
	return true
}

// cycleFocus moves the focus to the next (or previous) control; by region
// jumps between the navigation and the view's main widget.
func (s *Scene) cycleFocus(forward, region bool) {
	ws := s.widgets()
	if region {
		ws = []toolkit.Widget{s.nav, s.main()}
	}
	i := -1
	for k, w := range ws {
		if w == s.focus {
			i = k
		}
	}
	step := 1
	if !forward {
		step = len(ws) - 1
	}
	s.setFocus(ws[(i+step+len(ws))%len(ws)])
}

// main is the view's principal widget (where F6 lands).
func (s *Scene) main() toolkit.Widget {
	switch s.app.View.Get() {
	case vm.ViewContainers:
		return s.cTable
	case vm.ViewImages:
		return s.iTable
	case vm.ViewVolumes:
		return s.vTable
	case vm.ViewNetworks:
		return s.nTable
	case vm.ViewSurfaces:
		return s.nav
	}
	return s.term
}
