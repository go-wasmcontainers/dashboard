package vm

import (
	"strings"
	"testing"
)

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

// skipComma stops at the next value or at the closing bracket, stringEnd after
// the closing quote, not at an escaped one.
func TestWalkSteps(t *testing.T) {
	for _, c := range []struct {
		step      func([]byte, int) int
		name, in  string
		from, end int
	}{
		{skipComma, "skipComma", ` , 1]`, 0, 3},
		{skipComma, "skipComma", ` ]`, 0, 1},
		{stringEnd, "stringEnd", `"a\"b"x`, 0, 6},
		{stringEnd, "stringEnd", `"\\"x`, 0, 4},
		{valueEnd, "valueEnd", `{"a":"}"},`, 0, 9},
	} {
		if got := c.step([]byte(c.in), c.from); got != c.end {
			t.Errorf("%s(%q, %d) = %d, want %d", c.name, c.in, c.from, got, c.end)
		}
	}
}

// eachMember hands out every known member, value whole, in document order.
// It follows TestWalkSteps, so that a broken step is named before it crashes.
func TestEachMember(t *testing.T) {
	var got []string
	eachMember([]byte(`{ "Policy" : "a\"}b" , "x":[1,{}] , "Gateway":{"Kind":"k"} , "State":1 }`), func(name string, v []byte) {
		got = append(got, name+"="+string(v))
	})
	want := `policy="a\"}b"|gateway={"Kind":"k"}|state=1`
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("members %s, want %s", s, want)
	}
}

func TestWalkRefusesTheWrongKind(t *testing.T) {
	// Fatalf: reading an array as an object goes on to run off its end.
	for _, v := range []string{`["egress",1]`, `[{"egress":1}]`, `"egress"`, `1`} {
		eachMember([]byte(v), func(name string, _ []byte) { t.Fatalf("%s: member %q of a non-object", v, name) })
	}
	var f egressFold
	// A string that would read as an empty list, were its kind not looked at.
	if f.allowList([]byte(`"]"`)); f.allow.found {
		t.Fatal("a string was read as a list")
	}
	f.allowList([]byte(`{}`))
	if f.allow.found {
		t.Error("an object was read as a list")
	}
}
