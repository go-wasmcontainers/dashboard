package vm

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-widgets/mvvm"
)

// level is one container's sound level.
type level struct {
	volume int
	muted  bool
}

// Sound is the one store of sound levels (volume 0 to 100, muted), keyed by
// the audio key: the stream's container, which the engine takes from
// runtime.Spec.ID, that is the container's full ID. A GPU pane and a node of
// the topology graph hold the same *Sound, so each shows what the other did,
// and a container with no pane can still be muted.
//
// Three levels act on the page's audio graph (the playground's web/audio.js):
// a container's gain node (SetAudio), the page-wide mute (SetGlobalAudio) and,
// for a group (a network, a project), one call per member (SetMuted). Per
// container levels survive the page-wide mute, as in the page.
type Sound struct {
	audio  func(container string, volume float64, muted bool) bool
	global func(muted bool)
	levels map[string]level
	active map[string]bool

	// All is the page-wide mute.
	All *mvvm.Observable[bool]
	// Refused says why the last level change did not take ("" when it did).
	Refused *mvvm.Observable[string]
	// Revision counts changes (a level, the page mute, the active set): views
	// that draw sound state subscribe to it.
	Revision *mvvm.Observable[int]
}

func newSound() *Sound {
	return &Sound{levels: map[string]level{}, active: map[string]bool{},
		All: mvvm.NewObservable(false), Refused: mvvm.NewObservable(""), Revision: mvvm.NewObservable(0)}
}

// MaxSoundKeys bounds the levels kept (one per distinct container named). It is
// the page's own bound (web/audio.js keeps 256 preferences), so the two agree.
const MaxSoundKeys = 256

// MaxAudioKey bounds an audio key, in UTF-16 code units (a JavaScript string's
// length): the page's own bound (web/audio.js refuses a longer container). A
// key is an identity: one over the bound is refused, never shortened.
const MaxAudioKey = 256

// ValidAudioKey reports whether key can name a container's sound: not empty, at
// most MaxAudioKey UTF-16 code units, and text that survived the trip from the
// page unchanged (a lone surrogate or invalid UTF-8 arrives as U+FFFD, which
// would make two keys one).
func ValidAudioKey(key string) bool {
	if key == "" || !utf8.ValidString(key) {
		return false
	}
	units := 0
	for _, r := range key {
		if r == utf8.RuneError {
			return false
		}
		units += utf16.RuneLen(r)
		if units > MaxAudioKey {
			return false
		}
	}
	return true
}

// overAudioKey reports whether key is over MaxAudioKey, reading no further
// than the bound.
func overAudioKey(key string) bool {
	units := 0
	for _, r := range key {
		units += utf16.RuneLen(r)
		if units > MaxAudioKey {
			return true
		}
	}
	return false
}

// SetAudio sets how a container's level reaches the page's audio graph. f
// reports whether the page took the level; false is a refusal the dashboard
// shows (Refused) instead of a mute that sounds on.
func (s *Sound) SetAudio(f func(container string, volume float64, muted bool) bool) { s.audio = f }

// SetGlobalAudio sets how the page-wide mute reaches the page's audio graph.
func (s *Sound) SetGlobalAudio(f func(muted bool)) { s.global = f }

func (s *Sound) bump() { s.Revision.Set(s.Revision.Get() + 1) }

// Level is the volume (0 to 100) and mute of a container; unset is 100,
// not muted.
func (s *Sound) Level(container string) (volume int, muted bool) {
	if l, ok := s.levels[container]; ok {
		return l.volume, l.muted
	}
	return 100, false
}

// evict frees one slot by dropping a level that is already the default (volume
// 100, not muted; the least key, so the choice is the same every time): the
// page's audio goes back to its defaults for it, which changes nothing. A level
// the user set, a muted one or a quieter one, is never dropped: that would make
// the container loud. It reports whether a slot was freed.
func (s *Sound) evict() bool {
	victim := ""
	for k, l := range s.levels {
		if !l.muted && l.volume == 100 && (victim == "" || k < victim) {
			victim = k
		}
	}
	if victim == "" {
		return false
	}
	delete(s.levels, victim)
	if s.audio != nil {
		s.audio(victim, 1, false)
	}
	return true
}

// update applies f to a container's level and reports whether it took. A
// refusal (the bound is reached and no kept level is a default one that could
// make room, or the page refused the level) leaves the level as it was and says so on Refused: a mute
// that did nothing must never look like a mute.
func (s *Sound) update(container string, f func(level) level, notify bool) bool {
	if container == "" {
		return false
	}
	why := s.apply(container, f)
	s.Refused.Set(why)
	if why != "" {
		return false
	}
	if notify {
		s.bump()
	}
	return true
}

// apply is update without the report: it returns why the level did not take
// ("" when it did).
func (s *Sound) apply(container string, f func(level) level) string {
	if !ValidAudioKey(container) {
		return "sound: not a container the page can name: " + Clean(container, 12)
	}
	v, m := s.Level(container)
	_, known := s.levels[container]
	l := f(level{v, m})
	l.volume = min(max(l.volume, 0), 100)
	if !known && len(s.levels) >= MaxSoundKeys {
		if l == (level{100, false}) {
			return "" // already the page's default: nothing to keep, nothing to refuse
		}
		if !s.evict() {
			return fmt.Sprintf("sound: %d containers already have a set or muted level; reset one first", MaxSoundKeys)
		}
	}
	if s.audio != nil && !s.audio(container, float64(l.volume)/100, l.muted) {
		return "sound: the page refused the level of " + Clean(container, 12)
	}
	s.levels[container] = l
	return ""
}

// SetVolume sets a container's volume (0 to 100).
func (s *Sound) SetVolume(container string, percent int) {
	s.update(container, func(l level) level { l.volume = percent; return l }, true)
}

// StepVolume changes a container's volume by delta (VolumeStep, or its negative).
func (s *Sound) StepVolume(container string, delta int) {
	s.update(container, func(l level) level { l.volume += delta; return l }, true)
}

// ToggleMute mutes, or unmutes, a container.
func (s *Sound) ToggleMute(container string) {
	s.update(container, func(l level) level { l.muted = !l.muted; return l }, true)
}

// maxRefusedShown is how many refused members the refusal line names.
const maxRefusedShown = 3

// SetMuted mutes or unmutes every container of a group (a network's members,
// a project's services), each by its own level; one change is published.
func (s *Sound) SetMuted(containers []string, muted bool) {
	var refused []string
	first := ""
	for _, c := range containers {
		if c == "" {
			continue
		}
		if why := s.apply(c, func(l level) level { l.muted = muted; return l }); why != "" {
			refused = append(refused, Clean(c, 12))
			if first == "" {
				first = why
			}
		}
	}
	if len(refused) == 0 {
		s.Refused.Set("")
	} else {
		// One bounded line, the reason first: the count, then a few names.
		shown := refused[:min(len(refused), maxRefusedShown)]
		more := ""
		if len(refused) > len(shown) {
			more = fmt.Sprintf(" and %d more", len(refused)-len(shown))
		}
		s.Refused.Set(fmt.Sprintf("%s; not applied to %d: %s%s", first, len(refused), strings.Join(shown, ", "), more))
	}
	s.bump()
}

// AllMuted reports whether every one of the containers is muted (false for none).
func (s *Sound) AllMuted(containers []string) bool {
	if len(containers) == 0 {
		return false
	}
	for _, c := range containers {
		if _, m := s.Level(c); !m {
			return false
		}
	}
	return true
}

// SetAllMuted sets the page-wide mute. Per-container levels are kept.
func (s *Sound) SetAllMuted(muted bool) {
	s.All.Set(muted)
	if s.global != nil {
		s.global(muted)
	}
	s.bump()
}

// SetActive says which containers have a sound stream now (the page reports
// the labels of its open streams). The graph shows a speaker for these only.
// Keys are kept exactly as given; one that is not a ValidAudioKey is dropped.
func (s *Sound) SetActive(containers []string) {
	next := make(map[string]bool, len(containers))
	for _, c := range containers {
		if len(next) < MaxSoundKeys && ValidAudioKey(c) {
			next[c] = true
		}
	}
	if len(next) == len(s.active) {
		same := true
		for c := range next {
			if !s.active[c] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	s.active = next
	s.bump()
}

// Active reports whether a container has a sound stream now.
func (s *Sound) Active(container string) bool { return s.active[container] }

// ActiveIDs are the containers with a stream, sorted.
func (s *Sound) ActiveIDs() []string {
	out := make([]string, 0, len(s.active))
	for c := range s.active {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}
