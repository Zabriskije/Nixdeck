// Package nixos edits the containers' Nix files in the folder the app is given and rebuilds the
// system with them: for real (NewFiles, NewRebuild), or made up, for working on a machine
// without NixOS (NewDemo).
package nixos

import (
	"context"
	"errors"
	"time"

	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

var (
	// ErrNotManaged: the container is not declared in a file of the folder.
	ErrNotManaged = errors.New("not in the containers' folder")
	// ErrRunning: a rebuild is already running.
	ErrRunning = errors.New("a rebuild is already running")
)

// Files are the containers' Nix files the app may edit.
type Files interface {
	// Paths gives each editable container's service and its file.
	Paths() map[string]string
	// Read gives a container's file.
	Read(unit string) (string, error)
	// Write replaces a container's file.
	Write(unit, content string) error
}

// Rebuilder rebuilds the system from the configuration, files included.
type Rebuilder interface {
	// Start starts a rebuild and returns once it runs.
	Start(ctx context.Context) (systemd.Run, error)
	// Last says how the last rebuild went.
	Last(ctx context.Context) (systemd.Run, error)
	// Follow gives the output of the rebuild started at a time, at most the last of it, then
	// sends the new lines as they come, until ctx ends; then it closes the channel.
	Follow(ctx context.Context, started time.Time, last int) (journal.Page, <-chan []journal.Entry, error)
}
