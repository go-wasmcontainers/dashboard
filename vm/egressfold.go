package vm

import "encoding/json"

// egressFold reads an Egress object's candidates one at a time, in document
// order, keeping only what the answer needs: a repeated name costs nothing once
// it is read.
type egressFold struct {
	policy, reason, kind, operator, state firstString

	// Of the Logs statements: one that is true, one that is a bool, one that
	// is neither a bool nor null.
	logsTrue, logsBool, logsUnreadable bool

	denied struct {
		found bool
		lastDenial
	}

	allow struct {
		found bool
		n     int
		shown [maxAllowShown]allowEntry // the first n of them, up to all
	}
}

type allowEntry struct {
	Host string `json:"Host"`
	Port int    `json:"Port"`
}

type lastDenial struct {
	Host   string `json:"Host"`
	Reason string `json:"Reason"`
}

// firstString is the first of its candidates that is a string.
type firstString struct {
	s     string
	found bool
}

func (f *firstString) read(v []byte) {
	if !f.found && v[0] == '"' {
		f.s, f.found = decoded[string](v)
	}
}

func (f *egressFold) egress(name string, v []byte) {
	switch name {
	case "policy":
		f.policy.read(v)
	case "reason":
		f.reason.read(v)
	case "allowlist":
		f.allowList(v)
	case "counters":
		eachMember(v, f.counters)
	case "gateway":
		eachMember(v, f.gateway)
	}
}

func (f *egressFold) gateway(name string, v []byte) {
	switch name {
	case "kind":
		f.kind.read(v)
	case "operator":
		f.operator.read(v)
	case "state":
		f.state.read(v)
	case "logs":
		f.logs(v)
	}
}

// logs reads one Logs statement. Of several any readable true wins (RFC 8259
// section 4: the behaviour of repeated names is unpredictable, so none may
// reassure); a Logs that is not a bool is not a statement.
func (f *egressFold) logs(v []byte) {
	switch string(v) {
	case "true":
		f.logsTrue, f.logsBool = true, true
	case "false":
		f.logsBool = true
	case "null":
	default:
		f.logsUnreadable = true
	}
}

// logsKnown: a true is always known; a false beside a value that cannot be
// read ("true", 1) is no statement.
func (f *egressFold) logsKnown() bool {
	return f.logsTrue || (f.logsBool && !f.logsUnreadable)
}

// counters keeps the first LastDenied that is an object and decodes.
func (f *egressFold) counters(name string, v []byte) {
	if name != "lastdenied" || f.denied.found || v[0] != '{' {
		return
	}
	f.denied.lastDenial, f.denied.found = decoded[lastDenial](v)
}

// allowList keeps the first Allowlist that is an array whose every element
// decodes (null is an empty entry): how many it holds, and the first
// maxAllowShown of them.
func (f *egressFold) allowList(v []byte) {
	if f.allow.found || v[0] != '[' {
		return
	}
	n := 0
	// An array, not a slice: a list that fails late costs nothing gathered.
	var shown [maxAllowShown]allowEntry
	var a allowEntry // one for all, so that a long list does not allocate each
	for i := skipSpace(v, 1); v[i] != ']'; n++ {
		end := valueEnd(v, i)
		a = allowEntry{}
		switch el := v[i:end]; {
		case string(el) == "null", string(el) == "{}":
		case el[0] != '{', json.Unmarshal(el, &a) != nil:
			return
		}
		if n < maxAllowShown {
			shown[n] = a
		}
		i = skipComma(v, end)
	}
	f.allow.found, f.allow.n, f.allow.shown = true, n, shown
}
