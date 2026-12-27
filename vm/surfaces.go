package vm

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-widgets/mvvm"
)

// Frame is one presented image of a GPU surface: an ImageBitmap in the
// browser. Whoever holds it closes it, exactly once.
type Frame interface{ Close() }

// Surface limits: the size a surface opens at when it says none, the largest
// one accepted, how many panes there can be, and how many presentation times
// the frame-rate window keeps.
const (
	DefaultSurfaceW, DefaultSurfaceH = 640, 480
	MaxSurfaceW, MaxSurfaceH         = 1920, 1080
	MaxSurfaces                      = 16
	maxTimes                         = 120
)

// SurfaceRow is one surface pane.
type SurfaceRow struct {
	ID     uint32
	Title  string
	Status string
	W, H   int
	// Closed: the guest closed the surface; the pane keeps its last frame,
	// greyed, until it is dismissed.
	Closed bool
	// Shown: a frame has been presented (the pane has an image to draw).
	Shown bool
	// Volume (0 to 100) and Muted are the level of the pane's container's
	// sound (go-wasmcontainers/engine, run --audio). They belong to the
	// container: two panes of one container show the same.
	Volume int
	Muted  bool
	// NoSound: the pane's container key is over the page's bound, so it has
	// no level: Volume and Muted say nothing.
	NoSound bool
}

// VolumeStep is how much one press of a pane's volume buttons changes it.
const VolumeStep = 10

// containerIDLen is the length of a container's full ID (a SHA-256 in hex).
const containerIDLen = 64

type surface struct {
	row        SurfaceRow
	container  string
	label      string // the text of a container key too long to keep
	pid        uint32
	pending    Frame
	pendingSeq uint64
	pw, ph     int
	lastSeq    uint64
	times      []time.Time
	move       *SurfaceInput // the pointer move waiting for this frame
	dx, dy     float64       // the relative motion waiting for this frame, surface pixels
	capture    bool          // the guest wants the pointer locked to the pane
}

// Surfaces holds the GPU surfaces the engine reports: the panes, and the
// newest frame of each until it is presented. Every frame it is given is
// closed and acknowledged exactly once: presented, replaced by a newer one,
// for a surface that is unknown or closed, or out of order. The engine
// paces its guest on those acknowledgements, so none may be lost.
type Surfaces struct {
	app   *App
	ack   func(surface uint32, seq uint64)
	input func(SurfaceInput)
	byID  map[uint32]*surface
	// said is the last sound refusal a pane put on the app's error line.
	said string
	// Rows are the panes, by surface ID.
	Rows *mvvm.ObservableList[SurfaceRow]
}

// newSurfaces builds the panes over the app's sound store: a level changed
// elsewhere (the topology graph) repaints the panes' rows.
func newSurfaces(a *App) *Surfaces {
	s := &Surfaces{app: a, byID: map[uint32]*surface{}, Rows: mvvm.NewObservableList[SurfaceRow]()}
	a.Sound.Revision.SubscribeChanged(s.publish)
	// A level that took since, from a pane or the graph, ends the refusal a
	// pane put on the error line; any other error stays.
	a.Sound.Refused.SubscribeChanged(func() {
		if a.Sound.Refused.Get() == "" && a.Error.Get() == s.said {
			a.Error.Set("")
		}
	})
	return s
}

// SetAudio sets how a container's sound level reaches the page's audio graph.
func (s *Surfaces) SetAudio(f func(container string, volume float64, muted bool) bool) {
	s.app.Sound.SetAudio(f)
}

// container is the audio key of pane id ("" when the engine did not say which
// container it is: such a pane has no sound to control).
func (s *Surfaces) container(id uint32) string {
	if sf, ok := s.byID[id]; ok {
		return sf.container
	}
	return ""
}

// change applies a level change to pane id's container. A refusal is said on
// the app's error line: the pane has nowhere of its own to show it.
func (s *Surfaces) change(id uint32, f func(container string)) {
	// A key too long to keep names no sound: said, like any other refusal.
	if sf, ok := s.byID[id]; ok && sf.label != "" {
		why := fmt.Sprintf("sound: this pane's container key is over %d UTF-16 units, so it has no level to set", MaxAudioKey)
		s.app.Sound.Refused.Set(why)
		s.app.Error.Set(why)
		s.said = why
		return
	}
	c := s.container(id)
	if c == "" {
		return
	}
	f(c)
	if why := s.app.Sound.Refused.Get(); why != "" {
		s.app.Error.Set(why)
		s.said = why
	}
}

// SetVolume sets the volume (0 to 100) of the sound of pane id's container.
func (s *Surfaces) SetVolume(id uint32, percent int) {
	s.change(id, func(c string) { s.app.Sound.SetVolume(c, percent) })
}

// StepVolume changes the volume by delta (VolumeStep, or its negative).
func (s *Surfaces) StepVolume(id uint32, delta int) {
	s.change(id, func(c string) { s.app.Sound.StepVolume(c, delta) })
}

// ToggleMute mutes, or unmutes, the sound of pane id's container.
func (s *Surfaces) ToggleMute(id uint32) { s.change(id, s.app.Sound.ToggleMute) }

// SetAck sets how a frame is acknowledged to the engine ({t:"frame-ack"}).
func (s *Surfaces) SetAck(ack func(surface uint32, seq uint64)) { s.ack = ack }

func (s *Surfaces) acknowledge(id uint32, seq uint64) {
	if s.ack != nil {
		s.ack(id, seq)
	}
}

// size bounds a reported size: unset or nonsense opens at the default, too
// large is clamped.
func size(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return DefaultSurfaceW, DefaultSurfaceH
	}
	return min(w, MaxSurfaceW), min(h, MaxSurfaceH)
}

// Open adds the pane of a surface (or reopens one with the same ID).
func (s *Surfaces) Open(id uint32, container string, pid uint32, w, h int) {
	sf, ok := s.byID[id]
	if !ok {
		if len(s.byID) >= MaxSurfaces {
			s.app.Error.Set(fmt.Sprintf("surface %d not shown: at most %d surface panes", id, MaxSurfaces))
			return
		}
		sf = &surface{}
		s.byID[id] = sf
	}
	s.drop(sf)
	w, h = size(w, h)
	// The container is the pane's audio key: kept exactly as given, and
	// cleaned where it is shown (owner). One over the page's bound is not
	// kept at all: the page cannot name it, and it is never shortened.
	// Only a bounded, cleaned text of it is left, for the title.
	label := ""
	if overAudioKey(container) {
		container, label = "", Clean(container, 64)
	}
	*sf = surface{container: container, label: label, pid: pid, row: SurfaceRow{ID: id, W: w, H: h}}
	s.publish()
}

// Resize changes a surface's size.
func (s *Surfaces) Resize(id uint32, w, h int) {
	if sf, ok := s.byID[id]; ok && !sf.row.Closed {
		sf.row.W, sf.row.H = size(w, h)
		s.publish()
	}
}

// Close marks a surface closed; its pane keeps the last frame, greyed.
func (s *Surfaces) Close(id uint32) {
	if sf, ok := s.byID[id]; ok {
		s.drop(sf)
		sf.row.Closed = true
		s.publish()
	}
}

// Dismiss removes a pane, and reports whether there was one (the view then
// forgets its image).
func (s *Surfaces) Dismiss(id uint32) bool {
	sf, ok := s.byID[id]
	if !ok {
		return false
	}
	s.drop(sf)
	delete(s.byID, id)
	s.publish()
	return true
}

// drop closes and acknowledges the frame a surface holds, if any.
func (s *Surfaces) drop(sf *surface) {
	if sf.pending != nil {
		sf.pending.Close()
		s.acknowledge(sf.row.ID, sf.pendingSeq)
		sf.pending = nil
	}
}

// Frame takes frame seq of surface id. Only the newest is kept: an older
// one still waiting is closed and acknowledged as dropped, and so is a frame
// for a surface that is unknown or closed, or one that does not come after
// the last.
func (s *Surfaces) Frame(id uint32, seq uint64, w, h int, f Frame) {
	sf, ok := s.byID[id]
	if !ok || sf.row.Closed || seq <= sf.lastSeq {
		f.Close()
		s.acknowledge(id, seq)
		return
	}
	s.drop(sf)
	sf.pending, sf.pendingSeq, sf.lastSeq = f, seq, seq
	sf.pw, sf.ph = size(w, h)
}

// Take hands over the frame waiting for surface id, with its size; the
// caller draws it, closes it, and calls Presented.
func (s *Surfaces) Take(id uint32) (f Frame, seq uint64, w, h int, ok bool) {
	sf, found := s.byID[id]
	if !found || sf.pending == nil {
		return nil, 0, 0, 0, false
	}
	f, seq, w, h = sf.pending, sf.pendingSeq, sf.pw, sf.ph
	sf.pending = nil
	return f, seq, w, h, true
}

// Presented acknowledges frame seq of surface id, drawn, and counts it in
// the frame rate.
func (s *Surfaces) Presented(id uint32, seq uint64, w, h int) {
	s.acknowledge(id, seq)
	sf, ok := s.byID[id]
	if !ok {
		return
	}
	now := s.app.now()
	sf.times = append(sf.times, now)
	cut := 0
	for cut < len(sf.times) && now.Sub(sf.times[cut]) >= time.Second {
		cut++
	}
	if len(sf.times)-cut > maxTimes {
		cut = len(sf.times) - maxTimes
	}
	sf.times = append(sf.times[:0], sf.times[cut:]...)
	sf.row.W, sf.row.H, sf.row.Shown = w, h, true
	s.publish()
}

// FPS is how many frames were presented in the last second.
func (s *Surfaces) FPS(id uint32) int {
	sf, ok := s.byID[id]
	if !ok {
		return 0
	}
	n := 0
	now := s.app.now()
	for _, t := range sf.times {
		if now.Sub(t) < time.Second {
			n++
		}
	}
	return n
}

// Has reports whether surface id has a pane (whatever the rows show while
// they are being rewritten).
func (s *Surfaces) Has(id uint32) bool {
	_, ok := s.byID[id]
	return ok
}

// Find returns the pane of surface id.
func (s *Surfaces) Find(id uint32) (SurfaceRow, bool) {
	for i := 0; i < s.Rows.Len(); i++ {
		if r := s.Rows.At(i); r.ID == id {
			return r, true
		}
	}
	return SurfaceRow{}, false
}

// IDs are the surfaces with a pane, in order.
func (s *Surfaces) IDs() []uint32 {
	ids := make([]uint32, 0, len(s.byID))
	for id := range s.byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// exactOwner is the name of the row whose ID is the surface's key, and whether
// there is one. Every row is looked at, the ones the search box hides too.
func (s *Surfaces) exactOwner(sf *surface) (name string, found bool) {
	// A row's ID is the engine's cleaned (Containers.apply): the key, given
	// as it is, is also compared cleaned the same way.
	listed := Clean(sf.container, 128)
	for _, r := range s.app.Containers.all {
		// A row with nothing to show for an ID names no pane.
		if ShortID(r.ID) == "" {
			continue
		}
		if r.ID == sf.container {
			return r.Name, true
		}
		if r.ID == listed {
			return r.Name, true
		}
	}
	return "", false
}

// owner names the container of a surface: its name when the engine says
// which container it is (and the dashboard knows it), else its ID, else
// the process.
func (s *Surfaces) owner(sf *surface) string {
	// A key over the bound names no row: only its text is shown.
	if sf.label != "" {
		return ShortID(sf.label)
	}
	// The engine did not say: no row is it, not even one listed with no ID.
	if sf.container == "" {
		return fmt.Sprintf("pid %d", sf.pid)
	}
	// The row that is the key comes first: an earlier one that only shares the
	// short ID must not take the name.
	name, found := s.exactOwner(sf)
	if found {
		return name
	}
	// A key as long as a container ID names that container or none: only a
	// shorter one is looked up by its short ID.
	if len(strings.TrimPrefix(Clean(sf.container, 128), "sha256:")) < containerIDLen {
		for _, r := range s.app.Containers.all {
			if ShortID(r.ID) == "" {
				continue
			}
			if r.ID == sf.container || ShortID(r.ID) == ShortID(sf.container) {
				return r.Name
			}
		}
	}
	// The engine's text: cleaned before any of it is shown.
	shown := Clean(sf.container, 64)
	if shown == "" {
		return fmt.Sprintf("pid %d", sf.pid)
	}
	return ShortID(shown)
}

// publish rewrites the rows from the surfaces.
func (s *Surfaces) publish() {
	rows := make([]SurfaceRow, 0, len(s.byID))
	for _, id := range s.IDs() {
		sf := s.byID[id]
		r := sf.row
		r.Title = fmt.Sprintf("%s — surface %d", s.owner(sf), id)
		r.Volume, r.Muted = s.app.Sound.Level(sf.container)
		if sf.label != "" {
			r.Volume, r.Muted, r.NoSound = 0, false, true
		}
		switch {
		case r.Closed:
			r.Status = fmt.Sprintf("%dx%d, closed", r.W, r.H)
		case !r.Shown:
			r.Status = fmt.Sprintf("%dx%d, waiting for first frame", r.W, r.H)
		default:
			r.Status = fmt.Sprintf("%dx%d, %d fps", r.W, r.H, s.FPS(id))
		}
		rows = append(rows, r)
	}
	replace(s.Rows, rows)
}
