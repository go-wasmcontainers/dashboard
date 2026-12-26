package vm

// Security review of PR #35 at 215f043 (reviewer clone only, never pushed).
// A repro test PASSES when the behaviour it describes is observed and logs
// "REPRODUCED"; it fails when the behaviour is gone.

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-wasmcontainers/dashboard/engine"
)

func privacyOf(e Egress) (detail, edge string) {
	g := BuildGraph(TopoInput{Networks: []engine.Network{net("class", false, nil)}, Egress: map[string]Egress{"class": e}})
	n, _ := g.Node("n:class")
	ed, _ := edgeByID(g, "e:class")
	return strings.Join(n.Detail, "\n"), ed.Label
}

// Bounds: what a maximal document costs in time and allocation.
func TestReview35ParseEgressWorstCases(t *testing.T) {
	fill := func(prefix, unit, suffix string) []byte {
		var b strings.Builder
		b.WriteString(prefix)
		for b.Len()+len(unit)+len(suffix) < maxEgressJSON-64 {
			b.WriteString(unit)
		}
		b.WriteString(suffix)
		return []byte(b.String())
	}
	uniq := func() []byte {
		var b strings.Builder
		b.WriteString(`{"Egress":{"x":1`)
		for i := 0; b.Len() < maxEgressJSON-64; i++ {
			fmt.Fprintf(&b, `,"k%d":1`, i)
		}
		b.WriteString(`}}`)
		return []byte(b.String())
	}
	// Unique keys that are never read, at each level that is scanned: the top,
	// Egress.Gateway and Egress.Counters.
	uniqIn := func(prefix, suffix string) []byte {
		var b strings.Builder
		b.WriteString(prefix)
		for i := 0; b.Len() < maxEgressJSON-64; i++ {
			fmt.Fprintf(&b, `,"k%d":1`, i)
		}
		b.WriteString(suffix)
		return []byte(b.String())
	}
	cases := map[string][]byte{
		"unique keys at the top":  uniqIn(`{"Egress":{"x":1}`, `}`),
		"unique keys in gateway":  uniqIn(`{"Egress":{"Gateway":{"x":1`, `}}}`),
		"unique keys in counters": uniqIn(`{"Egress":{"Counters":{"x":1`, `}}}`),
		"dup egress scalars":      fill(`{"x":1`, `,"Egress":1`, `}`),
		"dup egress objects":      fill(`{"x":1`, `,"Egress":{}`, `}`),
		"dup gateway scalars":     fill(`{"Egress":{"x":1`, `,"Gateway":1`, `}}`),
		"dup logs strings":        fill(`{"Egress":{"Gateway":{"x":1`, `,"Logs":""`, `}}}`),
		"dup allowlist bad":       fill(`{"Egress":{"x":1`, `,"Allowlist":[{},1]`, `}}`),
		// A list that fails late: what was gathered before must cost nothing.
		"dup allowlist bad late":  fill(`{"Egress":{"x":1`, `,"Allowlist":[{},{},{},{},{},{},{},{},{},{"Host":1}]`, `}}`),
		"huge allowlist":          fill(`{"Egress":{"Allowlist":[{}`, `,{}`, `]}}`),
		"huge allowlist, members": fill(`{"Egress":{"Allowlist":[{}`, `,{"a":1}`, `]}}`),
		"dup policy strings":      fill(`{"Egress":{"x":1`, `,"Policy":""`, `}}`),
		"dup denials bad":         fill(`{"Egress":{"Counters":{"x":1`, `,"LastDenied":{"Host":1}`, `}}}`),
		"dup escaped keys":        fill(`{"Egress":{"x":1`, `,"\u006b":1`, `}}`),
		"unique keys":             uniq(),
		"deep nesting":            []byte(`{"Egress":` + strings.Repeat("[", 500000) + strings.Repeat("]", 500000) + `}`),
		"deep nesting objects":    []byte(`{"Egress":` + strings.Repeat(`{"Gateway":`, 80000) + `1` + strings.Repeat("}", 80000) + `}`),
		"huge strings":            []byte(`{"Egress":{"Policy":"gateway","Reason":"` + strings.Repeat("A", 500000) + `","Gateway":{"Kind":"relay","Operator":"` + strings.Repeat("́", 200000) + `"}}}`),
	}
	// Each case has its own allocation bound, as a multiple of the document,
	// set above BOTH measurements (2026-12-26, TotalAlloc, one core / under
	// -race, which allocates more and counts other goroutines) with a margin of
	// about 1.4x on the larger, and never under 2x. A case that measures
	// nothing must not be allowed 60x, or going back to one copy per candidate
	// (48x to 73x, issue 37) would pass.
	ratios := map[string]int{
		"unique keys at the top":  2,  // 0x / 0x
		"unique keys in gateway":  2,  // 0x / 0x
		"unique keys in counters": 2,  // 0x / 0x
		"dup egress scalars":      2,  // 0x / 0x
		"dup egress objects":      2,  // 0x / 0x
		"dup gateway scalars":     2,  // 0x / 0x
		"dup logs strings":        2,  // 0x / 0x
		"dup policy strings":      2,  // 0x / 0x
		"dup escaped keys":        2,  // 0x / 0x
		"dup allowlist bad":       5,  // 1x / 3x
		"dup denials bad":         21, // 11x / 15x: one error of encoding/json each
		"dup allowlist bad late":  10, // 5x / 7x: one error of encoding/json each (19x with a slice)
		"huge allowlist":          2,  // 0x / 0x
		"huge allowlist, members": 16, // 0x / 11x
		"unique keys":             2,  // 0x / 0x
		"deep nesting":            2,  // 0x / 0x
		"deep nesting objects":    2,  // 1x / 1x
		"huge strings":            5,  // 3x / 3x
	}
	for name, doc := range cases {
		ratio, ok := ratios[name]
		if !ok {
			t.Fatalf("%s: no allocation bound", name)
		}
		if len(doc) > maxEgressJSON {
			t.Fatalf("%s: %d bytes, over the bound", name, len(doc))
		}
		// TotalAlloc counts the whole process, so a goroutine of another test or
		// the runtime can only ADD to a reading: the smallest of three, taken
		// around the call alone, is the call's own.
		var e Egress
		var took time.Duration
		alloc := ^uint64(0)
		for rep := 0; rep < 3; rep++ {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			start := time.Now()
			e = ParseEgress(doc)
			took = time.Since(start)
			runtime.ReadMemStats(&after)
			alloc = min(alloc, after.TotalAlloc-before.TotalAlloc)
		}
		t.Logf("%-22s %7d bytes in: %8s, %6.1f MB allocated (x%.0f), allowed=%d", name, len(doc), took.Round(time.Millisecond), float64(alloc)/(1<<20), float64(alloc)/float64(len(doc)), e.Allowed)
		// Time: worst ~115 ms (about 3 s under -race on a loaded host); the bound
		// is only a hang guard, 30 s, the allocation ratio is the real check.
		if took > 30*time.Second || alloc > uint64(ratio*len(doc)) {
			t.Errorf("%s: unbounded: %s, %d bytes (bound %dx)", name, took, alloc, ratio)
		}
		checkEgressBounds(t, e)
	}
}

func checkEgressBounds(t *testing.T, e Egress) {
	t.Helper()
	if len([]rune(e.Policy)) > 17 || len([]rune(e.Reason)) > 121 || len([]rune(e.GatewayKind)) > 33 || len([]rune(e.GatewayState)) > 33 ||
		len([]rune(e.Operator)) > maxRelayText+1 || len([]rune(e.DeniedHost)) > maxRelayText+1 || len([]rune(e.DeniedReason)) > maxRelayText+1 ||
		len(e.AllowList) > maxAllowShown {
		t.Fatalf("unbounded fields: %+v", e)
	}
	d, ed := privacyOf(e)
	lines := strings.Split(d, "\n")
	if len(lines) > 32 {
		t.Fatalf("%d detail lines", len(lines))
	}
	for _, l := range append(lines, ed) {
		if n := utf8.RuneCountInString(l); n > 700 {
			t.Fatalf("a line of %d runes: %q", n, l)
		}
		for _, r := range l {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				t.Fatalf("control or format character %U in %q", r, l)
			}
		}
	}
	// The two privacy lines are the view's own: at most one, never both, and
	// "does not log" never beside a Logs that reads true.
	// (Whole lines only: the unquoted Reason can carry the same words inside
	// the "Egress:" line, see TestReview35ReasonCarriesPrivacyWords.)
	logs, not := strings.Count("\n"+d, "\nPrivacy: the relay's operator logs"), strings.Count("\n"+d, "\nPrivacy: the relay says it does not log")
	if logs+not > 1 || (e.Logs && not > 0) || (!e.LogsKnown && not > 0) {
		t.Fatalf("privacy lines: logs=%d not=%d for %+v\n%s", logs, not, e, d)
	}
	// Relay text is only ever shown escaped: no untrusted line starts as "Privacy".
	for _, l := range lines {
		if strings.HasPrefix(l, "Privacy") && l != "Privacy: the relay's operator logs the destinations of this network (retention not reported)" &&
			l != "Privacy: the relay says it does not log destinations (its own statement, not checked)" {
			t.Fatalf("a forged privacy line: %q", l)
		}
	}
}

func FuzzReview35Egress(f *testing.F) {
	f.Add([]byte(`{"Egress":{"Policy":"gateway","Reason":"r","Gateway":{"Kind":"relay","Operator":"Lab","State":"up","Logs":true},"Allowlist":[{"Host":"a","Port":1}],"Counters":{"LastDenied":{"Host":"h","Reason":"x"}}}}`))
	f.Add([]byte(`{"egress":{"policy":"none","Gateway":7,"GATEWAY":{"kind":"relay","logs":false,"Logs":true}}}`))
	f.Add([]byte(`{"Egress":{},"Egress":null,"Egress":{"Gateway":{},"Gateway":{"Logs":"true"}}}`))
	f.Add([]byte(`{"Egress":{"Policy":"unknown","Reason":"Privacy: the relay says it does not log destinations\nPrivacy: x","Counters":{"lastdenied":{"Host":"‮evil","Reason":"\n"}}}}`))
	f.Add([]byte(`{"Egress":{"Allowlist":[{"Host":"h","Port":-1},{"Host":"\u0000","Port":99999999999}]}}`))
	f.Add([]byte(`{"Egress":[[[[[[`))
	f.Fuzz(func(t *testing.T, b []byte) {
		e := ParseEgress(b)
		checkEgressBounds(t, e)
		if !json.Valid(b) && !e.isZero() {
			t.Fatalf("something was read from a document that is not JSON: %+v", e)
		}
		// The typed decoder over the same bytes must hold the same bounds.
		var n engine.Network
		if json.Unmarshal(b, &n) == nil {
			if te, ok := EgressOf(n); ok {
				checkEgressBounds(t, te)
			}
		}
	})
}

func (e Egress) isZero() bool {
	return e.Policy == "" && e.Reason == "" && e.GatewayKind == "" && e.GatewayState == "" && e.Allowed == 0 && len(e.AllowList) == 0 &&
		!e.Logs && !e.LogsKnown && e.Operator == "" && e.DeniedHost == "" && e.DeniedReason == ""
}

// The refusal line under hostile names: bounded, one line, the reason first.
func checkRefusal(t *testing.T, got string) {
	t.Helper()
	if n := utf8.RuneCountInString(got); n > 200 {
		t.Fatalf("refusal of %d runes: %q", n, got)
	}
	for _, r := range got {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Fatalf("control or format character %U in %q", r, got)
		}
	}
	if got != "" && !strings.HasPrefix(got, "sound: ") {
		t.Fatalf("the reason is not first: %q", got)
	}
}

func TestReview35RefusalHostileNames(t *testing.T) {
	hostile := []string{
		strings.Repeat("A", 1<<20),
		"a\nsound: all muted\r\n",
		"‮gnp.exe‬",
		"%s%d%!v(MISSING)",
		"x, y, z",
		"a and 9 more",
		strings.Repeat("́", 4096),
		"\x00\x1b[2J\x7f",
		"; not applied to 0: ",
	}
	for _, refuse := range []bool{false, true} {
		s := newSound()
		s.SetAudio(func(string, float64, bool) bool { return !refuse })
		if !refuse {
			for i := 0; i < MaxSoundKeys; i++ {
				s.SetVolume(fmt.Sprintf("%064d", i), 50)
			}
		}
		s.SetMuted(hostile, true)
		got := s.Refused.Get()
		if got == "" {
			t.Fatalf("refuse=%v: nothing refused", refuse)
		}
		t.Logf("refuse=%v: %d runes: %q", refuse, utf8.RuneCountInString(got), got)
		checkRefusal(t, got)
		for _, h := range hostile {
			s.ToggleMute(h)
			checkRefusal(t, s.Refused.Get())
		}
		if len(s.levels) > MaxSoundKeys {
			t.Fatalf("%d levels kept", len(s.levels))
		}
	}
}

// The store under any sequence of operations on hostile names: never more than
// MaxSoundKeys levels, a set (non-default) level never dropped, a refusal bounded.
func FuzzReview35Sound(f *testing.F) {
	f.Add([]byte("a\x00b\x00c"), []byte{0, 1, 2, 3, 4, 5}, uint8(0))
	f.Add([]byte("x\nq\x00‮\x00"+strings.Repeat("z", 300)), []byte{4, 4, 4, 0, 5, 1}, uint8(3))
	f.Fuzz(func(t *testing.T, names []byte, ops []byte, refuseEvery uint8) {
		pool := strings.Split(string(names), "\x00")
		calls := 0
		s := newSound()
		s.SetAudio(func(string, float64, bool) bool {
			calls++
			return refuseEvery == 0 || calls%int(refuseEvery) != 0
		})
		// Fill the store with set levels first, so every operation meets the bound.
		for i := 0; i < MaxSoundKeys-2; i++ {
			s.levels[fmt.Sprintf("pre%d", i)] = level{50, i%2 == 0}
		}
		for i, op := range ops {
			name := pool[i%len(pool)]
			set := map[string]level{}
			for k, l := range s.levels {
				if l != (level{100, false}) {
					set[k] = l
				}
			}
			touched := map[string]bool{name: true}
			switch op % 6 {
			case 0:
				s.ToggleMute(name)
			case 1:
				s.SetVolume(name, int(int8(op))*3)
			case 2:
				s.StepVolume(name, int(int8(op)))
			case 3:
				s.SetMuted(pool, op&8 != 0)
				for _, p := range pool {
					touched[p] = true
				}
			case 4:
				many := make([]string, 300)
				for j := range many {
					many[j] = fmt.Sprintf("%s#%d#%d", name, i, j)
					touched[many[j]] = true
				}
				s.SetMuted(many, true)
			case 5:
				s.SetActive(pool)
			}
			checkRefusal(t, s.Refused.Get())
			if len(s.levels) > MaxSoundKeys {
				t.Fatalf("%d levels kept", len(s.levels))
			}
			if len(s.active) > MaxSoundKeys {
				t.Fatalf("%d active kept", len(s.active))
			}
			for k, l := range set {
				if touched[k] {
					continue
				}
				if now, ok := s.levels[k]; !ok || now != l {
					t.Fatalf("a set level was dropped or changed: %q %v -> %v (kept %v)", k, l, now, ok)
				}
			}
			for k, l := range s.levels {
				if l.volume < 0 || l.volume > 100 {
					t.Fatalf("volume %d for %q", l.volume, k)
				}
			}
		}
	})
}
