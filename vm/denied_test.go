package vm

import (
	"strings"
	"testing"

	"github.com/go-wasmcontainers/engine/api"

	"github.com/go-wasmcontainers/dashboard/engine"
)

// A relay sends an empty host for a name that is not on the allowlist: the
// denial is still shown, with its reason, on both decoding paths.
func TestDenialWithoutHostKeepsItsReason(t *testing.T) {
	typed := func(host, reason string) Egress {
		n := net("n", false, nil)
		n.Egress = api.NetworkEgress{Policy: "gateway", Gateway: &api.EgressGateway{Kind: "relay", State: "up"}}
		n.Egress.Counters.LastDenied = &api.EgressDenial{Host: host, Reason: reason}
		e, ok := EgressOf(n)
		if !ok {
			t.Fatal("a typed egress was not used")
		}
		return e
	}
	raw := func(host, reason string) Egress { return ParseEgress(relayDoc("", host, reason)) }
	shown := func(e Egress) (badges []string, line string) {
		g := BuildGraph(TopoInput{Networks: []engine.Network{net("n", false, nil)}, Egress: map[string]Egress{"n": e}})
		hub, _ := g.Node("n:n")
		for _, l := range hub.Detail {
			if strings.HasPrefix(l, "Last denied") {
				line = l
			}
		}
		return hub.Badges, line
	}
	const detail = "Last denied (unverified text sent by the relay, not a checked host name) "
	for path, parse := range map[string]func(string, string) Egress{"ParseEgress": raw, "EgressOf": typed} {
		e := parse("", "not on the allowlist")
		badges, line := shown(e)
		want := `unnamed host reason "not on the allowlist"`
		if len(badges) != 1 || badges[0] != "last denied (unverified text) "+want || line != detail+want {
			t.Errorf("%s: badges %q, line %q", path, badges, line)
		}
		// A host really called that is quoted, so the two cannot be confused.
		if badges, _ := shown(parse("unnamed host", "")); len(badges) != 1 || badges[0] != `last denied (unverified text) "unnamed host"` {
			t.Errorf("%s: a named host: %q", path, badges)
		}
		for _, nothing := range [][2]string{{"", ""}, {"", "ㅤ "}} {
			if badges, line := shown(parse(nothing[0], nothing[1])); len(badges) != 0 || line != "" {
				t.Errorf("%s %q: badges %q, line %q", path, nothing, badges, line)
			}
		}
	}
}
