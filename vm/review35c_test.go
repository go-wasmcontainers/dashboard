package vm

// Security review of PR #35, round 2, at 513c956 (reviewer clone only, never
// pushed). A repro test PASSES when the behaviour it describes is observed and
// logs "REPRODUCED"; it fails when the behaviour is gone.

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-wasmcontainers/dashboard/engine"
)

// C1: the typed path reconciles only when GatewayKind is not empty
// (vm/app.go). A gateway with no Kind, or one nulled by a repeated name, whose
// typed Logs came out false is never reconciled: the Logs:true the same
// document holds is hidden, through the whole refresh.
func TestReview35cTypedPathNoKindHidesLogs(t *testing.T) {
	for name, doc := range map[string]string{
		"no kind, true then false": `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"State":"up","Logs":true,"Logs":false}}}`,
		"gateway then null":        `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","State":"up","Logs":true},"Gateway":null}}`,
		"kind emptied":             `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true},"gateway":{"Kind":"","Logs":false}}}`,
	} {
		var n engine.Network
		if err := json.Unmarshal([]byte(doc), &n); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h := newHarness(t)
		h.f.set(func() {
			h.f.netErr = nil
			h.f.networks = []engine.Network{n}
			h.f.netInspect = doc
		})
		h.refresh()
		g := h.app.Topology.Graph()
		node, _ := g.Node("n:class")
		ed, _ := edgeByID(g, "e:class")
		d := strings.Join(node.Detail, "\n")
		raw := ParseEgress([]byte(doc))
		h.f.mu.Lock()
		inspected := 0
		for _, c := range h.f.calls {
			if strings.HasPrefix(c, "network inspect ") {
				inspected++
			}
		}
		h.f.mu.Unlock()
		if !raw.Logs || !strings.Contains(d, "logs the destinations") || !strings.Contains(ed.Label, "logged") || inspected == 0 {
			t.Errorf("%s: raw.Logs=%v, inspected=%d:\n%s\n%s", name, raw.Logs, inspected, d, ed.Label)
		}
	}
}

// C2: Kind and State are still shown unquoted: together they carry the view's
// privacy sentence into the detail pane and the edge.
func TestReview35cKindStateCarryPrivacyWords(t *testing.T) {
	e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":{"Kind":"Privacy: the relay says it does","State":"not log destinations"}}}`))
	d, ed := privacyOf(e)
	if e.LogsKnown {
		t.Fatalf("%+v\n%s", e, d)
	}
	for _, l := range strings.Split(d, "\n") {
		if strings.HasPrefix(l, "Privacy") {
			t.Errorf("a privacy line without a statement: %q", l)
		}
	}
	if !strings.Contains(d, `kind "Privacy: the relay says it does"`) || !strings.Contains(d, `state "not log destinations"`) || !strings.Contains(ed, `(kind \"Privacy`) && !strings.Contains(ed, `(kind "Privacy`) {
		t.Errorf("kind and state not quoted:\n%s\nedge %q", d, ed)
	}
}

// The reconcile costs one inspect per typed gateway network: bounded by the
// network cap, whatever the engine lists.
func TestReview35cReconcileInspectsBounded(t *testing.T) {
	var nets []engine.Network
	for i := 0; i < 500; i++ {
		var n engine.Network
		doc := fmt.Sprintf(`{"Name":"n%d","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay"}}}`, i)
		if err := json.Unmarshal([]byte(doc), &n); err != nil {
			t.Fatal(err)
		}
		nets = append(nets, n)
	}
	h := newHarness(t)
	h.f.set(func() {
		h.f.netErr = nil
		h.f.networks = nets
		h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`
	})
	h.refresh()
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	inspected := 0
	for _, c := range h.f.calls {
		if strings.HasPrefix(c, "network inspect ") {
			inspected++
		}
	}
	t.Logf("%d inspects for %d listed networks", inspected, len(nets))
	if inspected > MaxTopoNetworks {
		t.Errorf("%d inspects, over the cap of %d", inspected, MaxTopoNetworks)
	}
}

// What merging same-named objects costs on a maximal document.
func TestReview35cMergeWorstCases(t *testing.T) {
	fill := func(prefix, unit, suffix string) []byte {
		var b strings.Builder
		b.WriteString(prefix)
		for b.Len()+len(unit)+len(suffix) < maxEgressJSON-64 {
			b.WriteString(unit)
		}
		b.WriteString(suffix)
		return []byte(b.String())
	}
	cases := map[string][]byte{
		"dup egress full":       fill(`{"x":1`, `,"Egress":{"Policy":1,"Gateway":{"Kind":1,"Logs":true},"Counters":{"LastDenied":1}}`, `}`),
		"dup egress empty":      fill(`{"x":1`, `,"Egress":{}`, `}`),
		"dup gateway empty":     fill(`{"Egress":{"x":1`, `,"Gateway":{}`, `}}`),
		"dup gateway logs":      fill(`{"Egress":{"x":1`, `,"Gateway":{"Logs":false}`, `}}`),
		"dup logs in one":       fill(`{"Egress":{"Gateway":{"x":1`, `,"Logs":false`, `}}}`),
		"dup counters denied":   fill(`{"Egress":{"x":1`, `,"Counters":{"LastDenied":7}`, `}}`),
		"dup allowlist strings": fill(`{"Egress":{"x":1`, `,"Egress":{"Allowlist":"a"}`, `}}`),
		"many keys many objs":   fill(`{"x":1`, `,"Egress":{"a":1,"b":1,"c":1,"d":1,"e":1,"f":1,"g":1,"h":1}`, `}`),
	}
	for name, doc := range cases {
		if len(doc) > maxEgressJSON {
			t.Fatalf("%s: %d bytes", name, len(doc))
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		start := time.Now()
		e := ParseEgress(doc)
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		alloc := after.TotalAlloc - before.TotalAlloc
		t.Logf("%-22s %7d bytes in: %8s, %6.1f MB allocated (x%.0f), logs=%v known=%v", name, len(doc), took.Round(time.Millisecond), float64(alloc)/(1<<20), float64(alloc)/float64(len(doc)), e.Logs, e.LogsKnown)
		if took > 40*time.Second || alloc > 512<<20 {
			t.Errorf("%s: unbounded: %s, %d bytes", name, took, alloc)
		}
		checkEgressBounds(t, e)
	}
}

// Merging must not let a decoy reassure: over every way of splitting the
// statement across repeated objects, a readable true anywhere shows as logged,
// and "does not log" needs a readable false and no true.
func FuzzReview35cMergeNeverReassures(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7})
	f.Add([]byte{9, 9, 1, 0, 3, 3, 3, 250, 17})
	f.Fuzz(func(t *testing.T, plan []byte) {
		if len(plan) > 64 {
			plan = plan[:64]
		}
		logsVals := []string{`true`, `false`, `null`, `"true"`, `1`, `{}`, `[true]`}
		gwKeys := []string{"Gateway", "gateway", "GATEWAY", "gateWay"}
		lgKeys := []string{"Logs", "logs", "LOGS"}
		egKeys := []string{"Egress", "egress", "EGRESS"}
		anyT, anyF := false, false
		var eg []string
		var gw []string
		var members []string
		flushGw := func() {
			if members != nil {
				gw = append(gw, `{`+strings.Join(members, ",")+`}`)
				members = nil
			}
		}
		var top []string
		flushEg := func() {
			flushGw()
			if gw != nil {
				eg = append(eg, gw...)
				gw = nil
			}
			if eg != nil {
				var parts []string
				for i, g := range eg {
					parts = append(parts, fmt.Sprintf(`%q:%s`, gwKeys[i%len(gwKeys)], g))
				}
				top = append(top, fmt.Sprintf(`%q:{"Policy":"gateway",%s}`, egKeys[len(top)%len(egKeys)], strings.Join(parts, ",")))
				eg = nil
			}
		}
		for i, p := range plan {
			switch p % 8 {
			case 0:
				flushGw()
			case 1:
				flushEg()
			case 2:
				members = append(members, `"Kind":"relay"`)
			case 3:
				flushGw()
				gw = append(gw, []string{`7`, `null`, `{}`, `"x"`, `[]`}[int(p/8)%5])
			default:
				v := logsVals[int(p/8)%len(logsVals)]
				members = append(members, fmt.Sprintf(`%q:%s`, lgKeys[i%len(lgKeys)], v))
				anyT = anyT || v == `true`
				anyF = anyF || v == `false`
			}
		}
		flushEg()
		doc := []byte(`{` + strings.Join(top, ",") + `}`)
		if !json.Valid(doc) {
			t.Fatalf("the generator wrote bad JSON: %s", doc)
		}
		e := ParseEgress(doc)
		d, ed := privacyOf(e)
		if anyT && (!e.Logs || !strings.Contains(d, "logs the destinations") || !strings.Contains(ed, "destinations logged")) {
			t.Fatalf("a readable true is hidden: %s\n%+v\n%s\n%s", doc, e, d, ed)
		}
		if strings.Contains(d, "does not log") && (anyT || !anyF) {
			t.Fatalf("reassured without a readable false, or beside a true: %s\n%s", doc, d)
		}
		if !anyT && e.Logs {
			t.Fatalf("logged with no readable true: %s", doc)
		}
		// The typed path over the same document, reconciled, never reassures either.
		var n engine.Network
		if json.Unmarshal([]byte(`{"Name":"class",`+string(doc[1:])), &n) == nil {
			if te, ok := EgressOf(n); ok {
				r := ReconcileLogs(te, doc)
				td, _ := privacyOf(r)
				if strings.Contains(td, "does not log") && (anyT || !anyF) {
					t.Fatalf("typed+raw reassured: %s\n%s", doc, td)
				}
			}
		}
	})
}
