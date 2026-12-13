package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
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
	if password == "" {
		return errors.New("the password is empty")
	}
	fmt.Println(auth.Hash(password))
	return nil
}

// loadGate reads the password's hash from file; no file, no login.
func loadGate(file, stateDir string) (*auth.Gate, error) {
	if file == "" {
		return nil, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	p, err := auth.ParsePassword(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w (make one with `sysdeck hash-password`)", file, err)
	}
	return auth.NewGate(p, stateDir)
}
