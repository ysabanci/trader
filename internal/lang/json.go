package lang

import (
	"bytes"
	"encoding/json"
	"strings"
)

// JSON gives back an answer with its strings as say has them. say gets a string
// and the name it is under, the nearest one for a list; with key true the
// string is itself a name, inside the object called name. Everything else,
// numbers and order included, stays as it was written.
func JSON(src []byte, say func(name, value string, key bool) string) []byte {
	var out bytes.Buffer
	type open struct {
		list bool
		name string
	}
	var stack []open
	name, at := "", 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '{', '[':
			stack = append(stack, open{c == '[', name})
		case '}', ']':
			if len(stack) > 0 {
				name = stack[len(stack)-1].name
				stack = stack[:len(stack)-1]
			}
		case '"':
			end := i + 1
			for end < len(src) && src[end] != '"' {
				if src[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(src) {
				return src
			}
			s := string(src[i+1 : end])
			if strings.IndexByte(s, '\\') >= 0 && json.Unmarshal(src[i:end+1], &s) != nil {
				i = end
				continue
			}
			next := end + 1
			for next < len(src) && (src[next] == ' ' || src[next] == '\n') {
				next++
			}
			if len(stack) > 0 && !stack[len(stack)-1].list && next < len(src) && src[next] == ':' && src[i-1] != ':' {
				if en := say(stack[len(stack)-1].name, s, true); en != s {
					out.Write(src[at:i])
					out.WriteString(quote(en))
					at = end + 1
				}
				name = s
			} else if en := say(name, s, false); en != s {
				out.Write(src[at:i])
				out.WriteString(quote(en))
				at = end + 1
			}
			i = end
		}
	}
	if at == 0 {
		return src
	}
	out.Write(src[at:])
	return out.Bytes()
}
