package vm

import "testing"

func TestJSONObject(t *testing.T) {
	if got, ok := jsonObject([]byte(" \n{\"a\":1}")); !ok || string(got) != `{"a":1}` {
		t.Errorf("object: %q %v", got, ok)
	}
	for _, raw := range []string{"", "  ", "[1]", `"egress"`, "1", "null", "}", "x"} {
		if got, ok := jsonObject([]byte(raw)); ok || got != nil {
			t.Errorf("%q: %q %v, want no object", raw, got, ok)
		}
	}
}

func TestDecoded(t *testing.T) {
	if s, ok := decoded[string]([]byte(`"a"`)); !ok || s != "a" {
		t.Errorf("string: %q %v", s, ok)
	}
	// A candidate that does not decode leaves nothing behind.
	if d, ok := decoded[lastDenial]([]byte(`{"Host":"h","Reason":1}`)); ok || d != (lastDenial{}) {
		t.Errorf("wrong type: %+v %v", d, ok)
	}
}
