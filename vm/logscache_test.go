package vm

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/dashboard/engine"
)

// relayNets is n typed gateway networks named gen<g>-<i>.
func relayNets(t *testing.T, g, n int) []engine.Network {
	t.Helper()
	var nets []engine.Network
	for i := 0; i < n; i++ {
		var nw engine.Network
		doc := fmt.Sprintf(`{"Id":"id%d-%d","Name":"gen%d-%d","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay"}}}`, g, i, g, i)
		if err := json.Unmarshal([]byte(doc), &nw); err != nil {
			t.Fatal(err)
		}
		nets = append(nets, nw)
	}
	return nets
}

func (a *App) logsCacheLen() int {
	a.logsMu.Lock()
	defer a.logsMu.Unlock()
	return len(a.logsCache)
}

// TestLogsCachePrunedOnReconcile: a long-lived page that sees networks come and
// go keeps only the networks of the last read, and still caches a new one
// after more than the old cap's worth have passed through.
func TestLogsCachePrunedOnReconcile(t *testing.T) {
	h := newHarness(t)
	h.f.set(func() {
		h.f.netErr = nil
		h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`
	})
	const perGen = 5
	gens := 8*MaxTopoNetworks/perGen + 1 // far more networks seen than 4*MaxTopoNetworks
	for g := 0; g < gens; g++ {
		h.f.set(func() { h.f.networks = relayNets(t, g, perGen) })
		h.refresh()
		if got := h.app.logsCacheLen(); got != perGen {
			t.Fatalf("generation %d: cache holds %d entries, want the %d listed", g, got, perGen)
		}
	}
	// The newest generation is cached: a further refresh inspects nothing.
	h.f.set(func() { h.f.calls = nil })
	h.refresh()
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	for _, c := range h.f.calls {
		if strings.HasPrefix(c, "network inspect ") {
			t.Fatalf("a cached network was inspected again: %q", c)
		}
	}
}

// A network list that failed to read says nothing of which networks are gone:
// the cache is kept. This guards the `netErr == nil` condition around
// pruneLogs in read (an unreadable list has no live networks, so pruning it
// would empty the cache and re-inspect every network on the next read); it does
// not exercise the pruning itself, which TestLogsCachePrunedOnReconcile does.
// A second read after the list comes back must find the entries still cached.
func TestLogsCacheKeptWhenNetworksUnreadable(t *testing.T) {
	h := newHarness(t)
	h.f.set(func() {
		h.f.netErr = nil
		h.f.networks = relayNets(t, 0, 3)
		h.f.netInspect = `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`
	})
	h.refresh()
	h.f.set(func() { h.f.netErr = engine.ErrUnsupported })
	h.refresh()
	if got := h.app.logsCacheLen(); got != 3 {
		t.Fatalf("cache holds %d entries after an unreadable list, want 3", got)
	}
	h.f.set(func() { h.f.netErr = nil; h.f.calls = nil })
	h.refresh()
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	for _, c := range h.f.calls {
		if strings.HasPrefix(c, "network inspect ") {
			t.Fatalf("the cache was lost across an unreadable list: %q", c)
		}
	}
}
