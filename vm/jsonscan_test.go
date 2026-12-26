package vm

import "testing"

func TestMemberNameRefuses(t *testing.T) {
	for _, q := range []string{
		// Only \u is followed by hex digits: what follows another escape is
		// text, however much it looks like a code point.
		`"\/006Fperator"`,
		`"\n006Fperator"`,
		// U+016B is no "k", though its low byte is.
		"\"\u016Bind\"",
		`"\u016Bind"`,
	} {
		if got := memberName([]byte(q)); got != "" {
			t.Errorf("memberName(%s) = %q, want none", q, got)
		}
	}
}

// valueEnd is where the value ends, whatever comes after it.
func TestValueEnd(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{
		{`{}x`, 2},
		{`[[]]x`, 4},
		{`"a"x`, 3},
		{`1}`, 1},
		{`1]`, 1},
		{`1,2`, 1},
		{`true `, 4},
		{`[1, 2],`, 6},
		{`12`, 2},
	} {
		if got := valueEnd([]byte(c.in), 0); got != c.want {
			t.Errorf("valueEnd(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestWalkRefusesTheWrongKind(t *testing.T) {
	for _, v := range []string{`[{"egress":1}]`, `"egress"`, `1`} {
		eachMember([]byte(v), func(name string, _ []byte) { t.Errorf("%s: member %q of a non-object", v, name) })
	}
	var f egressFold
	f.allowList([]byte(`{}`))
	if f.allow.found {
		t.Error("an object was read as a list")
	}
}
