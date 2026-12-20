package compose

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The Nix text a conversion writes, laid out as nixfmt would: a value is a string, a raw
// expression, a bool, a number, a list of values or attrs.

// expr is Nix written as it is, such as `lib.mkForce "always"`.
type expr string

// attrs is an attribute set whose entries keep the order they were set in. A key is a path, its
// names joined by dots as Nix allows.
type attrs struct {
	keys [][]string
	vals []any
	// path writes the set, when it holds one entry, as part of its key: `a.b = 1;`.
	path bool
}

func (a *attrs) set(v any, path ...string) {
	a.keys = append(a.keys, path)
	a.vals = append(a.vals, v)
}

// at gives the attrs at a path, set empty first if missing.
func (a *attrs) at(path ...string) *attrs {
	for i, k := range a.keys {
		if slices.Equal(k, path) {
			return a.vals[i].(*attrs)
		}
	}
	sub := &attrs{path: true}
	a.set(sub, path...)
	return sub
}

func (a *attrs) empty() bool { return len(a.keys) == 0 }

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_'-]*$`)

var keywords = map[string]bool{
	"assert": true, "else": true, "if": true, "in": true, "inherit": true, "let": true,
	"or": true, "rec": true, "then": true, "with": true,
}

// name writes an attribute's name, quoted unless it is an identifier.
func name(s string) string {
	if identifier.MatchString(s) && !keywords[s] {
		return s
	}
	return nixString(s)
}

// nixString writes s as a Nix string, with nothing in it interpolated.
func nixString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "${", `\${`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

func write(b *strings.Builder, v any, depth int) {
	pad := strings.Repeat("  ", depth)
	switch v := v.(type) {
	case string:
		b.WriteString(nixString(v))
	case expr:
		b.WriteString(string(v))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case []any:
		if len(v) == 0 {
			b.WriteString("[ ]")
			return
		}
		if len(v) == 1 {
			if _, nested := v[0].(*attrs); !nested {
				b.WriteString("[ ")
				write(b, v[0], depth)
				b.WriteString(" ]")
				return
			}
		}
		b.WriteString("[\n")
		for _, e := range v {
			b.WriteString(pad + "  ")
			write(b, e, depth+1)
			b.WriteString("\n")
		}
		b.WriteString(pad + "]")
	case *attrs:
		if v.empty() {
			b.WriteString("{ }")
			return
		}
		b.WriteString("{\n")
		for i, path := range v.keys {
			val := v.vals[i]
			for {
				sub, ok := val.(*attrs)
				if !ok || !sub.path || len(sub.keys) != 1 {
					break
				}
				path = append(slices.Clip(path), sub.keys[0]...)
				val = sub.vals[0]
			}
			b.WriteString(pad + "  ")
			for j, k := range path {
				if j > 0 {
					b.WriteString(".")
				}
				b.WriteString(name(k))
			}
			b.WriteString(" = ")
			write(b, val, depth+1)
			b.WriteString(";\n")
		}
		b.WriteString(pad + "}")
	default:
		panic("compose: no Nix for a value of this type")
	}
}

// list turns a list of strings into a Nix list's values.
func list(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// inString escapes s to go inside a Nix string.
func inString(s string) string {
	q := nixString(s)
	return q[1 : len(q)-1]
}
