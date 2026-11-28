package vm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/dashboard/engine"
)

func gatewayHarness(t *testing.T, doc string) (*harness, engine.Network) {
	t.Helper()
	var n engine.Network
	if err := json.Unmarshal([]byte(doc), &n); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	h.f.set(func() {
		h.f.netErr = nil
		h.f.networks = []engine.Network{n}
		h.f.netInspect = doc
	})
	h.refresh()
	return h, n
}

func inspectCount(h *harness) int {
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	n := 0
	for _, c := range h.f.calls {
		if strings.HasPrefix(c, "network inspect ") {
			n++
		}
	}
	return n
}

// A typed Logs:true already says the worst; there is nothing to reconcile.
func TestReconcileSkipsTypedLogsTrue(t *testing.T) {
	h, _ := gatewayHarness(t, `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`)
	if got := inspectCount(h); got != 0 {
		t.Errorf("%d inspects for a typed Logs:true, want 0", got)
	}
	node, _ := h.app.Topology.Graph().Node("n:class")
	if d := strings.Join(node.Detail, "\n"); !strings.Contains(d, "logs the destinations") {
		t.Errorf("typed Logs:true not shown:\n%s", d)
	}
}

// A gateway with no state shows no state, rather than an empty quoted one.
func TestGatewayDetailOmitsEmptyState(t *testing.T) {
	h, _ := gatewayHarness(t, `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":true}}}`)
	node, _ := h.app.Topology.Graph().Node("n:class")
	d := strings.Join(node.Detail, "\n")
	if !strings.Contains(d, `Gateway kind "relay"`) || strings.Contains(d, "state") {
		t.Errorf("detail:\n%s", d)
	}
}

// A gateway state is shown, quoted, beside the kind.
func TestGatewayDetailShowsQuotedState(t *testing.T) {
	h, _ := gatewayHarness(t, `{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","State":"up","Logs":true}}}`)
	node, _ := h.app.Topology.Graph().Node("n:class")
	d := strings.Join(node.Detail, "\n")
	if !strings.Contains(d, `Gateway kind "relay" state "up"`) {
		t.Errorf("detail:\n%s", d)
	}
}
