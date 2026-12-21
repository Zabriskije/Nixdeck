package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/zabriskije/sysdeck/internal/auth"
)

// hashPassword asks for a password twice and prints its hash. Without a terminal it reads one
// line from standard input, for scripts.
func hashPassword() error {
	var password string
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		ask := func(prompt string) (string, error) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
		first, err := ask("Password: ")
		if err != nil {
			return err
		}
		again, err := ask("Again: ")
		if err != nil {
			return err
		}
		if first != again {
			return errors.New("the two passwords differ")
		}
		password = first
	} else {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return errors.New("no password on standard input")
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if err := auth.CheckLength(password); err != nil {
		return err
	}
	fmt.Println(auth.Hash(password))
	return nil
}

// loadGate returns the gate for mode: none for no password (no sign-in, or the proxy's), else
// the password from file, or the one chosen in the browser when file is empty.
func loadGate(mode, file, stateDir string) (*auth.Gate, error) {
	switch mode {
	case "none", "proxy":
		if file != "" {
			return nil, fmt.Errorf("-auth %s takes no -password-file", mode)
		}
		return nil, nil
	case "password":
	default:
		return nil, fmt.Errorf("-auth %q: password, proxy or none", mode)
	}
	if file == "" {
		return auth.NewGate(nil, stateDir)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	p, err := auth.ParsePassword(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w (make one with `sysdeck hash-password`)", file, err)
	}
	if stateDir != "" {
		chosen := filepath.Join(stateDir, auth.PasswordFile)
		if _, err := os.Stat(chosen); err == nil {
			slog.Warn("ignoring the password set in the browser: the configuration sets one", "file", chosen)
		}
	}
	return auth.NewGate(p, stateDir)
}
