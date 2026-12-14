package nixos

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Problem is what is wrong in a Nix file's text, and where: lines and columns count from 1.
type Problem struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

// Checker tells whether a Nix file's text is written right. It does not evaluate it: a wrong
// option or value shows only in the rebuild.
type Checker interface {
	// Check gives what is wrong in the text, or nil.
	Check(ctx context.Context, content string) (*Problem, error)
}

// Parser checks the text with Nix's own parser, `nix-instantiate --parse`.
type Parser struct{}

func (Parser) Check(ctx context.Context, content string) (*Problem, error) {
	cmd := exec.CommandContext(ctx, "nix-instantiate", "--parse", "-")
	cmd.Stdin = strings.NewReader(content)
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &exit) && ctx.Err() == nil:
		return parseProblem(stderr.String()), nil
	default:
		return nil, err
	}
}

var problemAt = regexp.MustCompile(`at «stdin»:(\d+):(\d+)`)

// parseProblem reads Nix's error: its first line, then where.
func parseProblem(out string) *Problem {
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	p := &Problem{Line: 1, Column: 1, Message: strings.TrimPrefix(first, "error: ")}
	if m := problemAt.FindStringSubmatch(out); m != nil {
		p.Line, _ = strconv.Atoi(m[1])
		p.Column, _ = strconv.Atoi(m[2])
	}
	return p
}

// pairs finds the first bracket without its pair, outside strings and comments: the demo's
// stand-in for Nix's parser.
func pairs(content string) *Problem {
	type open struct {
		char      rune
		line, col int
	}
	closing := map[rune]rune{'}': '{', ']': '[', ')': '('}
	var stack []open
	line, col := 1, 0
	inString, inComment := false, false
	for _, c := range content {
		col++
		switch {
		case c == '\n':
			line, col = line+1, 0
			inComment = false
		case inComment:
		case inString:
			inString = c != '"'
		case c == '"':
			inString = true
		case c == '#':
			inComment = true
		case c == '{' || c == '[' || c == '(':
			stack = append(stack, open{c, line, col})
		case closing[c] != 0:
			if len(stack) == 0 || stack[len(stack)-1].char != closing[c] {
				return &Problem{Line: line, Column: col, Message: "syntax error, unexpected '" + string(c) + "'"}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		return &Problem{Line: line, Column: col + 1, Message: "syntax error, unexpected end of file"}
	}
	return nil
}
