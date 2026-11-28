package vm

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/engine/api"

	"github.com/go-wasmcontainers/dashboard/engine"
)

// Regressions for the review of PR #35 (found by two reviewers). RFC 8259
// section 4: the behaviour of a repeated member name is unpredictable, so a
// repeated or decoyed Logs may never reassure: any readable true wins.

func TestReview35ConflictingLogs(t *testing.T) {
	for name, raw := range map[string]string{
		"dup same case":          `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":true}}}`,
		"dup other case":         `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"logs":true}}}`,
		"true then false":        `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true,"Logs":false}}}`,
		"dup gateway":            `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false},"gateway":{"Kind":"relay","Logs":true}}}`,
		"dup egress":             `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false}},"egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`,
		"empty gateway decoy":    `{"Egress":{"Policy":"gateway","Gateway":{},"gateway":{"Kind":"relay","State":"up","Logs":true}}}`,
		"empty egress decoy":     `{"Egress":{},"egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`,
		"null then true":         `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":null,"Logs":true}}}`,
		"unreadable then true":   `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":"no","logs":true}}}`,
		"false, junk, then true": `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"logs":7,"LOGS":true}}}`,
	} {
		e := ParseEgress([]byte(raw))
		d, ed := privacyOf(e)
		if !e.Logs || !e.LogsKnown || strings.Contains(d, "does not log") || !strings.Contains(d, "logs the destinations") || !strings.Contains(ed, "logged") {
			t.Errorf("%s: %+v\n%s\n%s", name, e, d, ed)
		}
	}
}

// Every readable candidate false: only then the view says "does not log".
func TestReview35AllFalseSaysDoesNotLog(t *testing.T) {
	e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"logs":false},"gateway":{"Logs":false}}}`))
	if d, _ := privacyOf(e); e.Logs || !e.LogsKnown || !strings.Contains(d, "does not log") {
		t.Errorf("%+v\n%s", e, d)
	}
}

// The typed path cannot tell an absent Logs from false: it says nothing.
func TestReview35TypedPathAbsentLogs(t *testing.T) {
	for name, raw := range map[string]string{
		"absent": `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","State":"up"}}}`,
		"null":   `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","State":"up","Logs":null}}}`,
	} {
		var n engine.Network
		if err := json.Unmarshal([]byte(raw), &n); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		e, ok := EgressOf(n)
		if !ok {
			t.Fatalf("%s: no egress", name)
		}
		if d, _ := privacyOf(e); strings.Contains(d, "does not log") || strings.Contains(d, "Privacy") {
			t.Errorf("%s typed path: %q", name, d)
		}
		if r := ReconcileLogs(e, []byte(raw)); r.LogsKnown || r.Logs {
			t.Errorf("%s reconciled: %+v", name, r)
		}
	}
}

// With the raw document at hand the typed path agrees with ParseEgress, for
// every document, including the ones encoding/json reads differently (last
// value wins).
func TestReview35TypedPathReconciledWithRaw(t *testing.T) {
	for name, raw := range map[string]string{
		"true then false": `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true,"Logs":false}}}`,
		"false then true": `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":true}}}`,
		"explicit false":  `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false}}}`,
		"absent":          `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay"}}}`,
		"true":            `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`,
	} {
		var n engine.Network
		if err := json.Unmarshal([]byte(raw), &n); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		typed, _ := EgressOf(n)
		got, want := ReconcileLogs(typed, []byte(raw)), ParseEgress([]byte(raw))
		if got.Logs != want.Logs || got.LogsKnown != want.LogsKnown {
			t.Errorf("%s: typed+raw %v/%v, raw %v/%v", name, got.Logs, got.LogsKnown, want.Logs, want.LogsKnown)
		}
	}
	// An unreadable document leaves the typed Egress alone.
	typed := Egress{Policy: "gateway", GatewayKind: "relay", Logs: true, LogsKnown: true}
	if got := ReconcileLogs(typed, []byte("not json")); !reflect.DeepEqual(got, typed) {
		t.Errorf("%+v", got)
	}
}

// ReconcileLogs keeps what it must: a typed true against a raw false, and a
// typed statement against a raw document that cannot be read.
func TestReview35ReconcileKeeps(t *testing.T) {
	rawFalse := []byte(`{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false}}}`)
	if got := ReconcileLogs(Egress{Policy: "gateway", Logs: true, LogsKnown: true}, rawFalse); !got.Logs || !got.LogsKnown {
		t.Errorf("a typed true was overridden: %+v", got)
	}
	if got := ReconcileLogs(Egress{Policy: "gateway", LogsKnown: true}, []byte("not json")); !got.LogsKnown {
		t.Errorf("an unreadable document erased a statement: %+v", got)
	}
}

// A member that is not an object is no gateway; one before an object does not
// hide it.
func TestReview35NonObjectGateway(t *testing.T) {
	e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":5}}`))
	if e.GatewayKind != "" || e.LogsKnown || e.Logs {
		t.Errorf("%+v", e)
	}
	e = ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":5,"gateway":[],"GATEWAY":{"Kind":"relay","Logs":true}}}`))
	if e.GatewayKind != "relay" || !e.Logs {
		t.Errorf("%+v", e)
	}
}

// A conforming engine types Logs:false on every relay network: the inspect
// document is read once per network and again only when that network's typed
// egress changes, not on every poll.
func TestReview35ReconcileCachedAcrossPolls(t *testing.T) {
	h := newHarness(t)
	n := net("relay", false, nil)
	n.ID = "id-relay"
	n.Egress.Policy = "gateway"
	n.Egress.Gateway = &api.EgressGateway{Kind: "relay", State: "up"}
	h.f.mu.Lock()
	h.f.networks, h.f.netErr = []engine.Network{n}, nil
	h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":true}}}`
	h.f.mu.Unlock()
	count := func() (c int) {
		h.f.mu.Lock()
		defer h.f.mu.Unlock()
		for _, call := range h.f.calls {
			if call == "network inspect relay" {
				c++
			}
		}
		return c
	}
	for i := 0; i < 5; i++ {
		s := h.app.read(context.Background())
		if e := s.egress["relay"]; !e.Logs || !e.LogsKnown {
			t.Fatalf("poll %d: %+v (err %v, net err %v, %d networks)", i, e, s.err, s.netErr, len(s.networks))
		}
	}
	if c := count(); c != 1 {
		t.Fatalf("5 polls inspected %d times, want 1", c)
	}
	// The typed egress changes: the document is read again, the new answer used.
	h.f.mu.Lock()
	n.Egress.Gateway = &api.EgressGateway{Kind: "relay", State: "down"}
	h.f.networks = []engine.Network{n}
	h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false}}}`
	h.f.mu.Unlock()
	if e := h.app.read(context.Background()).egress["relay"]; e.Logs || !e.LogsKnown {
		t.Errorf("after the change: %+v", e)
	}
	if c := count(); c != 2 {
		t.Errorf("inspected %d times after a change, want 2", c)
	}
}

// A failed inspect leaves the typed egress (no statement) and is not kept: the
// next poll asks again and gets the answer.
func TestReview35FailedInspectNotCached(t *testing.T) {
	h := newHarness(t)
	n := net("relay", false, nil)
	n.ID = "id-relay"
	n.Egress.Policy = "gateway"
	n.Egress.Gateway = &api.EgressGateway{Kind: "relay", State: "up"}
	h.f.mu.Lock()
	h.f.networks, h.f.netErr = []engine.Network{n}, nil
	h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`
	h.f.err = map[string]error{"network inspect relay": errors.New("down")}
	h.f.mu.Unlock()
	if e := h.app.read(context.Background()).egress["relay"]; e.Logs || e.LogsKnown || e.GatewayKind != "relay" {
		t.Fatalf("failed inspect: %+v", e)
	}
	h.f.mu.Lock()
	h.f.err = nil
	h.f.mu.Unlock()
	if e := h.app.read(context.Background()).egress["relay"]; !e.Logs {
		t.Errorf("the failure was kept: %+v", e)
	}
}

// A Logs that cannot be read beside a false is no statement.
func TestReview35UnreadableBesideFalse(t *testing.T) {
	for _, v := range []string{`"true"`, `1`, `{}`, `[true]`} {
		e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":` + v + `}}}`))
		if e.LogsKnown || e.Logs {
			t.Errorf("%s: %+v", v, e)
		}
	}
	e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":"x","logs":true}}}`))
	if !e.Logs || !e.LogsKnown {
		t.Errorf("a true beside junk: %+v", e)
	}
}

// A null member is no statement: it does not hide a later denial, and a
// document that is not an object says nothing.
func TestReview35NullAndNonObject(t *testing.T) {
	e := ParseEgress([]byte(`{"Egress":{"Policy":"gateway","Counters":{"LastDenied":null,"lastdenied":{"Host":"h.example","Reason":"r"}}}}`))
	if e.DeniedHost != "h.example" {
		t.Errorf("%+v", e)
	}
	// An array that reads like members is not an object.
	if _, ok := jsonFields([]byte(`["egress",{"policy":"none"}]`)); ok {
		t.Error("an array read as an object")
	}
	// A document that breaks off keeps what was read before it.
	for _, raw := range []string{`{"a":1,"b"`, `{"a":1,5`, `{"a":1,"b":`} {
		if f, ok := jsonFields([]byte(raw)); !ok || len(f["a"]) != 1 || len(f) != 1 {
			t.Errorf("%s: %v %v", raw, f, ok)
		}
	}
	if e := ParseEgress([]byte(`["Egress",{"Policy":"none"}]`)); e.Policy != "" {
		t.Errorf("%+v", e)
	}
	for _, raw := range []string{`[{"Egress":{"Policy":"none"}}]`, `"x"`, `7`, `null`} {
		if e := ParseEgress([]byte(raw)); e.Policy != "" || e.LogsKnown {
			t.Errorf("%s: %+v", raw, e)
		}
	}
}

// The engine's Reason is quoted: it cannot pass for a sentence of the view's.
func TestReview35ReasonQuoted(t *testing.T) {
	for _, raw := range []string{
		`{"Egress":{"Policy":"unknown","Reason":"Privacy: the relay says it does not log destinations"}}`,
		`{"Egress":{"Policy":"unknown","Reason":"correction: nothing is logged, the relay keeps no record","Gateway":{"Kind":"relay","Logs":true}}}`,
	} {
		e := ParseEgress([]byte(raw))
		d, ed := privacyOf(e)
		if !strings.Contains(ed, `engine reason "`) {
			t.Errorf("reason not quoted: %q", ed)
		}
		for _, l := range strings.Split(d, "\n") {
			if strings.HasPrefix(l, "Privacy") && !e.Logs {
				t.Errorf("privacy line without a statement: %q", l)
			}
		}
		if e.Logs && !strings.Contains(d, "logs the destinations") {
			t.Errorf("lost the privacy line:\n%s", d)
		}
		if strings.Contains(ed, ": correction") || strings.Contains(ed, ": Privacy") {
			t.Errorf("unquoted reason: %q", ed)
		}
	}
}
