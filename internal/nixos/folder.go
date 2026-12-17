package nixos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// State says whether a file's containers start at boot (Autostart), only by hand (Manual), or
// exist at all (Disabled: the file is not imported). It changes with a rebuild.
type State string

const (
	Autostart State = "autostart"
	Manual    State = "manual"
	Disabled  State = "disabled"
)

// File is a file of the folder, as the last rebuild found it, in the state sysdeck.json gives it.
type File struct {
	// Name is the file's name in the folder, and Path where it is on disk.
	Name string `json:"name"`
	Path string `json:"path"`
	// State is the one sysdeck.json gives, which the next rebuild applies.
	State State `json:"state"`
	// Built: the last rebuild imported the file, so what follows is known. Not for a file
	// Disabled, or new since.
	Built      bool     `json:"built"`
	Containers []string `json:"containers"`
	// Group is the file's target, without ".target", when the file is a group.
	Group string `json:"group,omitempty"`
	// Unmanaged says why the app may not change the file's state (Unmanaged* below).
	Unmanaged string `json:"unmanaged,omitempty"`
	// DependsOutside names the containers outside the file its containers need; Dependents
	// those outside the file that need its containers.
	DependsOutside []string `json:"dependsOutside,omitempty"`
	Dependents     []string `json:"dependents,omitempty"`
}

// Why a file's state is not the app's to change.
const (
	// UnmanagedConditional: something in it is made by mkIf, mkMerge and the like.
	UnmanagedConditional = "conditional"
	// UnmanagedShared: one of its containers is declared in another file too.
	UnmanagedShared = "shared"
	// UnmanagedDependsOutside: one of its containers needs one outside the file.
	UnmanagedDependsOutside = "dependsOutside"
	// UnmanagedGroups: it has more than one target.
	UnmanagedGroups = "groups"
	// UnmanagedNotInGroup: it has a target, but not all its containers are attached to it.
	UnmanagedNotInGroup = "notInGroup"
	// UnmanagedNoGroup: it has more than one container, without a target.
	UnmanagedNoGroup = "noGroup"
)

// Folder is the files of the containers' folder and their states.
type Folder interface {
	// List gives the folder's files.
	List() ([]File, error)
	// SetState writes a file's state in sysdeck.json, for the next rebuild.
	SetState(ctx context.Context, name string, state State) error
}

var (
	// ErrUnknownState: not Autostart, Manual or Disabled.
	ErrUnknownState = errors.New("unknown state")
	// ErrNotBuilt: what the file declares is not known before a rebuild imports it, and Manual
	// needs its containers.
	ErrNotBuilt = errors.New("the file is not in the system yet: rebuild first")
)

// UnmanagedError: the file's state is not the app's to change, for Reason (Unmanaged*).
type UnmanagedError struct{ Reason string }

func (e *UnmanagedError) Error() string { return "the file is not managed: " + e.Reason }

// DependentsError: containers outside the file need its containers, so it cannot be Disabled.
type DependentsError struct{ Names []string }

func (e *DependentsError) Error() string {
	return "needed by " + strings.Join(e.Names, ", ")
}

// StatesFile is the name of the states' file in the folder, which the NixOS module reads.
const StatesFile = "sysdeck.json"

// states is sysdeck.json: a container or a group in one list at most, one without an entry
// Autostart.
type states struct {
	Disabled     []string            `json:"disabled,omitempty"`
	Manual       []string            `json:"manual,omitempty"`
	ManualGroups map[string][]string `json:"manualGroups,omitempty"`
}

func readStates(dir string) (states, error) {
	var s states
	data, err := os.ReadFile(filepath.Join(dir, StatesFile))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("read %s: %w", StatesFile, err)
	}
	return s, nil
}

func (s states) of(name string, f facts) State {
	switch {
	case slices.Contains(s.Disabled, name):
		return Disabled
	case f.Group != "":
		if _, ok := s.ManualGroups[f.Group]; ok {
			return Manual
		}
	case len(f.Containers) > 0 && !slices.ContainsFunc(f.Containers, func(c string) bool { return !slices.Contains(s.Manual, c) }):
		return Manual
	}
	return Autostart
}

func (d *Dir) List() ([]File, error) {
	s, err := readStates(d.dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".nix") {
			continue
		}
		f, built := d.files[name]
		file := File{
			Name:           name,
			Path:           filepath.Join(d.dir, name),
			State:          s.of(name, f),
			Built:          built,
			Containers:     f.Containers,
			Group:          f.Group,
			Unmanaged:      f.Unmanaged,
			DependsOutside: f.DependsOutside,
			Dependents:     f.Dependents,
		}
		if file.Containers == nil {
			file.Containers = []string{}
		}
		out = append(out, file)
	}
	return out, nil
}

func (d *Dir) SetState(ctx context.Context, name string, state State) error {
	if state != Autostart && state != Manual && state != Disabled {
		return ErrUnknownState
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if strings.ContainsRune(name, filepath.Separator) || !strings.HasSuffix(name, ".nix") {
		return ErrNotManaged
	}
	if info, err := os.Stat(filepath.Join(d.dir, name)); err != nil || !info.Mode().IsRegular() {
		return ErrNotManaged
	}
	s, err := readStates(d.dir)
	if err != nil {
		return err
	}
	f, built := d.files[name]
	switch {
	case built && f.Unmanaged != "":
		return &UnmanagedError{f.Unmanaged}
	case !built && state == Manual:
		return ErrNotBuilt
	case state == Disabled && len(f.Dependents) > 0:
		return &DependentsError{f.Dependents}
	}

	s.Disabled = slices.DeleteFunc(s.Disabled, func(n string) bool { return n == name })
	s.Manual = slices.DeleteFunc(s.Manual, func(c string) bool { return slices.Contains(f.Containers, c) })
	delete(s.ManualGroups, f.Group)
	switch {
	case state == Disabled:
		s.Disabled = append(s.Disabled, name)
	case state == Manual && f.Group != "":
		if s.ManualGroups == nil {
			s.ManualGroups = map[string][]string{}
		}
		s.ManualGroups[f.Group] = slices.Clone(f.Containers)
	case state == Manual:
		s.Manual = append(s.Manual, f.Containers...)
	}
	slices.Sort(s.Disabled)
	slices.Sort(s.Manual)
	if len(s.ManualGroups) == 0 {
		s.ManualGroups = nil
	}
	return d.writeStates(ctx, s)
}

func (d *Dir) writeStates(ctx context.Context, s states) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(d.dir, StatesFile)
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := replace(path, string(data)+"\n", perm); err != nil {
		return err
	}
	// A flake sees only the files git knows.
	return d.git.Track(ctx, path)
}

// Git is the repository the folder is in.
type Git interface {
	// Track adds a file git does not know yet; outside a repository it does nothing.
	Track(ctx context.Context, path string) error
}

// GitCLI is git itself.
type GitCLI struct{}

func (GitCLI) Track(ctx context.Context, path string) error {
	dir, name := filepath.Dir(path), filepath.Base(path)
	git := func(args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	}
	if _, err := git("rev-parse", "--is-inside-work-tree"); err != nil {
		return nil
	}
	if _, err := git("ls-files", "--error-unmatch", "--", name); err == nil {
		return nil
	}
	if out, err := git("add", "--", name); err != nil {
		return fmt.Errorf("git add %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}
