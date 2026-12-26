package vm

import (
	"strconv"
	"unicode"
	"unicode/utf8"
)

// A walk over a JSON document that json.Valid has accepted, handing out
// sub-slices of it: nothing is copied and no token is boxed, so a key repeated
// a hundred thousand times costs no memory. None of these functions checks the
// syntax; on a document that was not validated they may panic.

// memberNames are the keys ParseEgress reads, at any level.
var memberNames = [...]string{"egress", "policy", "reason", "allowlist", "counters", "gateway", "lastdenied", "kind", "operator", "state", "logs"}

// maxNameLen is at least the length of the longest of memberNames.
const maxNameLen = 16

// memberName is the member of memberNames that the quoted key q spells, without
// regard to case (as strings.ToLower of the decoded key), or "". It decodes the
// key itself, so that keys written with escapes allocate nothing either.
func memberName(q []byte) string {
	var buf [maxNameLen]byte
	n := 0
	for i := 1; i < len(q)-1; {
		r, size := rune(q[i]), 1
		switch {
		case r >= utf8.RuneSelf:
			r, size = utf8.DecodeRune(q[i:])
		case r == '\\':
			if q[i+1] != 'u' {
				return "" // a quote, a slash or a control character: in no name
			}
			u, _ := strconv.ParseUint(string(q[i+2:i+6]), 16, 16) // four digits of a valid document
			r, size = rune(u), 6
		}
		i += size
		// Some letters outside ASCII have their lower case inside it (U+212A
		// KELVIN SIGN is "k"). Anything else outside it is in no name.
		if r = unicode.ToLower(r); r >= utf8.RuneSelf || n == len(buf) {
			return ""
		}
		buf[n] = byte(r)
		n++
	}
	for _, name := range memberNames {
		if string(buf[:n]) == name {
			return name
		}
	}
	return ""
}

// eachMember calls fn, in document order, for every member of the object v
// whose key is one of memberNames. A v that is not an object has no members.
func eachMember(v []byte, fn func(name string, value []byte)) {
	if v[0] != '{' {
		return
	}
	for i := skipSpace(v, 1); v[i] != '}'; {
		end := stringEnd(v, i)
		name := memberName(v[i:end])
		i = skipSpace(v, skipSpace(v, end)+1) // past the colon
		end = valueEnd(v, i)
		if name != "" {
			fn(name, v[i:end])
		}
		i = skipComma(v, end)
	}
}

// skipSpace is the index of the first byte at or after i that is not JSON space.
func skipSpace(v []byte, i int) int {
	for i < len(v) && (v[i] == ' ' || v[i] == '\t' || v[i] == '\n' || v[i] == '\r') {
		i++
	}
	return i
}

// skipComma goes from the end of a value to the next one, or to the closing
// bracket.
func skipComma(v []byte, i int) int {
	i = skipSpace(v, i)
	if v[i] == ',' {
		i = skipSpace(v, i+1)
	}
	return i
}

// stringEnd is the index after the string that starts at i.
func stringEnd(v []byte, i int) int {
	for i++; v[i] != '"'; i++ {
		if v[i] == '\\' {
			i++
		}
	}
	return i + 1
}

// valueEnd is the index after the value that starts at i. It does not recurse,
// so depth costs nothing.
func valueEnd(v []byte, i int) int {
	depth := 0
	for ; i < len(v); i++ {
		switch v[i] {
		case '"':
			i = stringEnd(v, i) - 1
		case '{', '[':
			depth++
			continue
		case '}', ']':
			if depth == 0 {
				return i // the end of a number or literal
			}
			depth--
		case ',', ' ', '\t', '\n', '\r':
			if depth == 0 {
				return i
			}
			continue
		default:
			continue
		}
		if depth == 0 {
			return i + 1
		}
	}
	return i
}
