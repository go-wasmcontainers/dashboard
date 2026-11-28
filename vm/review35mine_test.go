package vm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-wasmcontainers/dashboard/engine"
)

// A document that says both "does not log" and "logs" must not yield the
// "does not log" statement. first[bool] keeps the FIRST decodable value;
// encoding/json (the typed path, EgressOf) keeps the LAST.
func TestMineConflictingLogs(t *testing.T) {
	for name, raw := range map[string]string{
		"dup same case":  `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":true}}}`,
		"dup other case": `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"logs":true}}}`,
		"false+string":   `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":"true"}}}`,
		"false+number":   `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false,"Logs":1}}}`,
		"dup gateway":    `{"Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","Logs":false},"gateway":{"Kind":"relay","Logs":true}}}`,
	} {
		_, n, _ := gwGraph(raw)
		d := strings.Join(n.Detail, "\n")
		if strings.Contains(d, "does not log") {
			t.Errorf("%s: says 'does not log' although the document also says Logs:true", name)
		}
	}
}

// The typed path (engine >= v0.52.0) sets LogsKnown unconditionally: a Gateway
// with no Logs key reads as the statement "does not log", while ParseEgress of
// the same object says nothing (#34 item 1, the path the current engine uses).
func TestMineTypedPathAbsentLogs(t *testing.T) {
	var nets []engine.Network
	if err := json.Unmarshal([]byte(`[{"Name":"class","Egress":{"Policy":"gateway","Gateway":{"Kind":"relay","State":"up"}}}]`), &nets); err != nil {
		t.Fatal(err)
	}
	e, ok := EgressOf(nets[0])
	if !ok {
		t.Fatal("no egress")
	}
	g := BuildGraph(TopoInput{Networks: []engine.Network{net("class", false, nil)}, Egress: map[string]Egress{"class": e}})
	n, _ := g.Node("n:class")
	if d := strings.Join(n.Detail, "\n"); strings.Contains(d, "does not log") {
		t.Errorf("typed path, Logs absent: %q", d)
	}
}
