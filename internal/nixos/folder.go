package nixos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	// Path is the folder on disk.
	Path() string
	// List gives the folder's files.
	List() ([]File, error)
	// Read gives a file of the folder.
	Read(name string) (string, error)
	// Apply checks every change, then writes them all: the files' texts, and the states in
	// sysdeck.json, for the next rebuild.
	Apply(ctx context.Context, c Changes) error
}

// Changes are new texts and states for files of the folder, by name.
type Changes struct {
	Files  map[string]string `json:"files"`
	States map[string]State  `json:"states"`
}

var (
	// ErrUnknownState: not Autostart, Manual or Disabled.
	ErrUnknownState = errors.New("unknown state")
)

// NotInFolderError: the name is not a file of the folder.
type NotInFolderError struct{ File string }

func (e *NotInFolderError) Error() string { return e.File + " is not in the containers' folder" }

func (e *NotInFolderError) Unwrap() error { return ErrNotManaged }

// UnmanagedError: the file's state is not the app's to change, for Reason (Unmanaged*).
type UnmanagedError struct{ File, Reason string }

func (e *UnmanagedError) Error() string {
	return "the state of " + e.File + " is not the app's to change: " + e.Reason
}

// DependentsError: containers outside the file need its containers, so it cannot be Disabled.
type DependentsError struct {
	File  string
	Names []string
}

func (e *DependentsError) Error() string {
	return e.File + " is needed by " + strings.Join(e.Names, ", ")
}

// StatesFile is the name of the states' file in the folder, which the NixOS module reads.
const StatesFile = "sysdeck.json"

// states is sysdeck.json: files of the folder, each in one list at most, one in none
// Autostart. The NixOS module reads the containers of the Manual ones from the files themselves,
// so a file edited keeps its state.
type states struct {
	Disabled []string `json:"disabled,omitempty"`
	Manual   []string `json:"manual,omitempty"`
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

func (s states) of(name string) State {
	switch {
	case slices.Contains(s.Disabled, name):
		return Disabled
	case slices.Contains(s.Manual, name):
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
			State:          s.of(name),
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

func (d *Dir) Path() string { return d.dir }

// inFolder is the path of a file of the folder by its name, when it is one.
func (d *Dir) inFolder(name string) (string, error) {
	path := filepath.Join(d.dir, name)
	if strings.ContainsRune(name, filepath.Separator) || !strings.HasSuffix(name, ".nix") {
		return "", &NotInFolderError{name}
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", &NotInFolderError{name}
	}
	return path, nil
}

func (d *Dir) Read(name string) (string, error) {
	path, err := d.inFolder(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

func (d *Dir) Apply(ctx context.Context, c Changes) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	paths := map[string]string{}
	for name := range c.Files {
		path, err := d.inFolder(name)
		if err != nil {
			return err
		}
		paths[name] = path
	}
	if err := d.checkStates(c.States); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(c.Files)) {
		info, err := os.Stat(paths[name])
		if err != nil {
			return err
		}
		if err := replace(paths[name], c.Files[name], info.Mode().Perm()); err != nil {
			return err
		}
	}
	if len(c.States) == 0 {
		return nil
	}
	s, err := readStates(d.dir)
	if err != nil {
		return err
	}
	// Files no longer in the folder (renamed or deleted by hand) go too: the rebuild would stop on
	// them.
	drop := func(n string) bool {
		_, changed := c.States[n]
		_, err := os.Stat(filepath.Join(d.dir, n))
		return changed || err != nil
	}
	s.Disabled = slices.DeleteFunc(s.Disabled, drop)
	s.Manual = slices.DeleteFunc(s.Manual, drop)
	for name, state := range c.States {
		switch state {
		case Disabled:
			s.Disabled = append(s.Disabled, name)
		case Manual:
			s.Manual = append(s.Manual, name)
		}
	}
	slices.Sort(s.Disabled)
	slices.Sort(s.Manual)
	return d.writeStates(ctx, s)
}

// checkStates refuses a state that is unknown, for a file not in the folder or not managed, or
// Disabled for a file whose containers others need, unless those are Disabled too.
func (d *Dir) checkStates(states map[string]State) error {
	off := map[string]bool{}
	for name, state := range states {
		if state == Disabled {
			for _, c := range d.files[name].Containers {
				off[c] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(states)) {
		state := states[name]
		if state != Autostart && state != Manual && state != Disabled {
			return fmt.Errorf("%s: %w", name, ErrUnknownState)
		}
		if _, err := d.inFolder(name); err != nil {
			return err
		}
		f, built := d.files[name]
		if built && f.Unmanaged != "" {
			return &UnmanagedError{name, f.Unmanaged}
		}
		if state != Disabled {
			continue
		}
		if needing := slices.DeleteFunc(slices.Clone(f.Dependents), func(c string) bool { return off[c] }); len(needing) > 0 {
			return &DependentsError{name, needing}
		}
	}
	return nil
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
