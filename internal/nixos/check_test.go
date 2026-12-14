package nixos

import (
	"reflect"
	"testing"
)

func TestParseProblem(t *testing.T) {
	for _, c := range []struct {
		out  string
		want Problem
	}{
		{
			"error: syntax error, unexpected '}', expecting ';'\n       at «stdin»:1:9:\n            1| { a = 1 }\n             |         ^\n",
			Problem{1, 9, "syntax error, unexpected '}', expecting ';'"},
		},
		{
			"error: syntax error, unexpected end of file\n       at «stdin»:3:1:\n",
			Problem{3, 1, "syntax error, unexpected end of file"},
		},
		{"error: something else\n", Problem{1, 1, "something else"}},
	} {
		if got := parseProblem(c.out); !reflect.DeepEqual(*got, c.want) {
			t.Errorf("parseProblem(%q) = %+v, want %+v", c.out, *got, c.want)
		}
	}
}

func TestPairs(t *testing.T) {
	for _, c := range []struct {
		text string
		want *Problem
	}{
		{"{ a = [ 1 ]; }\n", nil},
		{"{ a = \"}\"; # )\n}", nil},
		{"{ a = 1;\n", &Problem{2, 1, "syntax error, unexpected end of file"}},
		{"{ a = ( 1 ]; }", &Problem{1, 11, "syntax error, unexpected ']'"}},
	} {
		if got := pairs(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("pairs(%q) = %+v, want %+v", c.text, got, c.want)
		}
	}
}
