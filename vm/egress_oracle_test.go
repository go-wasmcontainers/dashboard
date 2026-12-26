package vm

// The ParseEgress this package had before it walked the document in place
// (dashboard#37 item 1): it keeps a copy of every candidate of every name. It
// allocates up to 70x the document, and it is kept here, unchanged, as what
// ParseEgress must still answer.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func oracleParseEgress(raw []byte) Egress {
	if len(raw) == 0 || len(raw) > maxEgressJSON {
		return Egress{}
	}
	top, ok := jsonFieldsOf(raw, wantTop)
	if !ok || !json.Valid(raw) {
		return Egress{}
	}
	f := mergedObjects(top["egress"], wantEgress)
	policy, _ := first[string](f["policy"])
	reason, _ := first[string](f["reason"])
	allowlist, _ := first[[]struct {
		Host string `json:"Host"`
		Port int    `json:"Port"`
	}](f["allowlist"])
	counters := mergedObjects(f["counters"], wantCounters)
	d, _ := first[*struct {
		Host   string `json:"Host"`
		Reason string `json:"Reason"`
	}](counters["lastdenied"])
	in := egressFields{policy: policy, reason: reason, allowed: len(allowlist)}
	g := mergedObjects(f["gateway"], wantGateway)
	in.gwKind, _ = first[string](g["kind"])
	in.gwOperator, _ = first[string](g["operator"])
	in.gwState, _ = first[string](g["state"])
	in.logs, in.logsKnown = anyTrue(g["logs"])
	if d != nil {
		in.hasDenied, in.deniedHost, in.deniedReason = true, d.Host, d.Reason
	}
	for i, a := range allowlist {
		if i >= maxAllowShown {
			break
		}
		in.allow = append(in.allow, fmt.Sprintf("%s:%d", Clean(a.Host, 64), a.Port))
	}
	return in.build()
}

// jsonFields splits a JSON object into its members by lower-cased key, in
// document order. ok is false when raw is not an object.
func jsonFields(raw []byte) (map[string][]json.RawMessage, bool) {
	return jsonFieldsOf(raw, nil)
}

func jsonFieldsOf(raw []byte, want map[string]bool) (map[string][]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	out := map[string][]json.RawMessage{}
	for dec.More() {
		k, _ := dec.Token()
		key, _ := k.(string)
		key = strings.ToLower(key)
		if want != nil && !want[key] {
			var skip discard
			if dec.Decode(&skip) != nil {
				break
			}
			continue
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			break
		}
		out[key] = append(out[key], v)
	}
	return out, true
}

type discard struct{}

func (*discard) UnmarshalJSON([]byte) error { return nil }

var (
	wantTop      = map[string]bool{"egress": true}
	wantEgress   = map[string]bool{"policy": true, "reason": true, "allowlist": true, "counters": true, "gateway": true}
	wantCounters = map[string]bool{"lastdenied": true}
	wantGateway  = map[string]bool{"kind": true, "operator": true, "state": true, "logs": true}
)

func mergedObjects(c []json.RawMessage, want map[string]bool) map[string][]json.RawMessage {
	out := map[string][]json.RawMessage{}
	for _, r := range c {
		f, _ := jsonFieldsOf(r, want)
		for k, v := range f {
			out[k] = append(out[k], v...)
		}
	}
	return out
}

func anyTrue(c []json.RawMessage) (isTrue, known bool) {
	readable, unreadable := false, false
	for _, r := range c {
		if string(bytes.TrimSpace(r)) == "null" {
			continue
		}
		var b bool
		if json.Unmarshal(r, &b) != nil {
			unreadable = true
			continue
		}
		readable = true
		isTrue = isTrue || b
	}
	return isTrue, isTrue || (readable && !unreadable)
}

func first[T any](c []json.RawMessage) (T, bool) {
	for _, r := range c {
		if string(bytes.TrimSpace(r)) == "null" {
			continue
		}
		var v T
		if json.Unmarshal(r, &v) == nil {
			return v, true
		}
	}
	var zero T
	return zero, false
}

// egressSeeds are documents on which each rule of the reading decides.
var egressSeeds = []string{
	`{"Egress":{"Policy":"gateway","Reason":"r","Gateway":{"Kind":"relay","Operator":"Lab","State":"up","Logs":true},"Allowlist":[{"Host":"a","Port":1}],"Counters":{"LastDenied":{"Host":"h","Reason":"x"}}}}`,
	` { "egress" : { "policy" : 1 , "policy" : null , "Policy" : "none" , "POLICY" : "gateway" , "reason" : [ "}" , { "]" : "\"" } ] , "reason" : "r" } } `,
	"{\n\t\"Egress\"\r:\n{\"Gateway\":7,\"GATEWAY\":{\"kind\":\"relay\",\"logs\":false,\"Logs\":true},\"gateway\":{\"state\":\"up\",\"operator\":\"o\"}}\n}",
	`{"Egress":{},"Egress":null,"Egress":{"Gateway":{},"Gateway":{"Logs":"true","Logs":false,"Logs":null}}}`,
	`{"Egress":{"Gateway":{"Logs":false,"logs":null}},"Egress":{"Gateway":{"Logs":1}}}`,
	`{"\u0045gress":{"Po\u006cicy":"none","rea\u0073on":"x","Gateway":{"Kind":"a","` + "\u212a" + `ind":"b","\u212aind":"c"}}}`,
	`{"Egress":{"Gateway":{"` + "\u212a" + `ind":"kelvin"},"Pol` + "\u0130" + `cy":"dotted"}}`,
	`{"Egress":{"\n":1,"\/":2,"\"policy":3,"\ud83d\ude00":4,"\udc00policy":5,"policy\u0000":6,"\u0050\u004F\u004c\u0049\u0043\u0059":"none","é":7}}`,
	"{\"Egress\":{\"\xffpolicy\":1,\"policy\xff\":2,\"Polic\":3,\"reasons\":4}}",
	`{"Egress":{"a key much longer than any that is read":1,"allowlistallowlistallowlist":[],"Allowlist":{},"allowlist":[1],"allowlist":[{"Host":1}],"allowlist":[{"Port":99999999999999999999}],"allowlist":[null, {} ,{ },{"host":"h","PORT":2,"x":[[]]}],"allowlist":[]}}`,
	`{"Egress":{"Allowlist":[],"Allowlist":[{"Host":"late"}]}}`,
	`{"Egress":{"Allowlist":[{},{},{},{},{},{},{},{},{},{},{},{},{},{},{},{},{"Host":"17"},{}]}}`,
	`{"Egress":{"Counters":{"LastDenied":null,"LastDenied":"x","LastDenied":{"Host":1},"LastDenied":{}},"Counters":{"LastDenied":{"Host":"late"}}}}`,
	`{"Egress":{"Counters":[],"Counters":{"x":-1.5e3,"LastDenied":{"Reason":"no host"}}}}`,
	`{"Egress":{"Policy":"none"}}x`,
	`{"Egress":{"Policy":"none"}`,
	`[{"Egress":{"Policy":"none"}}]`,
	`"Egress"`,
	` 1 `,
	`{}`,
}

func FuzzEgressOracle(f *testing.F) {
	for _, s := range egressSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if got, want := ParseEgress(b), oracleParseEgress(b); !reflect.DeepEqual(got, want) {
			t.Errorf("%q:\n got %+v\nwant %+v", b, got, want)
		}
	})
}
