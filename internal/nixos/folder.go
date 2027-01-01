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
	"regexp"
	"slices"
	"strings"

	"github.com/zabriskije/nixdeck/internal/atomicfile"
)

// State says whether a file's containers start at boot (Autostart), only by hand (Manual), or
// exist at all (Disabled: the file is not imported). It changes with a rebuild.
type State string

const (
	Autostart State = "autostart"
	Manual    State = "manual"
	Disabled  State = "disabled"
)

// File is a file of the folder, as the last rebuild found it, in the state nixdeck.json gives it.
type File struct {
	// Name is the file's name in the folder, and Path where it is on disk.
	Name string `json:"name"`
	Path string `json:"path"`
	// State is the one nixdeck.json gives, which the next rebuild applies.
	State State `json:"state"`
	// Built: the last rebuild imported the file, so what follows is known. Not for a file
	// Disabled, or new since.
	Built      bool     `json:"built"`
	Containers []string `json:"containers"`
	// Units are the containers' services.
	Units []string `json:"units"`
	// Group is the file's target, without ".target", when the file is a group.
	Group string `json:"group,omitempty"`
	// OwnStart: the file says itself whether its containers start at boot (autoStart), Autostart
	// or Manual, so only Disabled is the app's to choose.
	OwnStart State `json:"ownStart,omitempty"`
	// Unmanaged says why the app may not change the file's state, when it may not.
	Unmanaged *Unmanaged `json:"unmanaged,omitempty"`
	// DependsOutside names the containers outside the file its containers need; Dependents
	// those outside the file that need its containers.
	DependsOutside []string    `json:"dependsOutside,omitempty"`
	Dependents     []Dependent `json:"dependents,omitempty"`
}

// Unmanaged is why the app may not change a file's state (Reason, one of Unmanaged* below),
// with the names that show it.
type Unmanaged struct {
	Reason string `json:"reason"`
	// Mk is the function hiding what the file declares, as written there (conditional).
	Mk string `json:"mk,omitempty"`
	// Container is the one at fault: declared in another file too (shared), needing one
	// outside the file (dependsOutside, Needs), or not attached to Group (notInGroup).
	Container string `json:"container,omitempty"`
	Needs     string `json:"needs,omitempty"`
	Group     string `json:"group,omitempty"`
	// File is the file of the folder with the other declaration (shared) or the one needed
	// (dependsOutside); empty when outside the folder.
	File string `json:"file,omitempty"`
}

// Dependent is a container outside a file that needs one of its containers, with its file in
// the folder (empty when outside it).
type Dependent struct {
	Name string `json:"name"`
	File string `json:"file,omitempty"`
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
	// Apply checks every change, then writes them all: the files' texts, the files deleted, and
	// the states in nixdeck.json, for the next rebuild, with the folder's files known to git.
	Apply(ctx context.Context, c Changes) error
}

// Changes are new texts and states for files of the folder, by name, the files to create (their
// text in Files, Autostart) and the files to delete (which take no text or state then).
type Changes struct {
	Files  map[string]string `json:"files"`
	States map[string]State  `json:"states"`
	Create []string          `json:"create"`
	Delete []string          `json:"delete"`
}

// validName is a new file's name: a letter, then letters, digits, - and _, then .nix. Its
// container takes the same name, so it must be one Nix reads unquoted.
var validName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*\.nix$`)

// BadNameError: a new file's name is not one validName allows.
type BadNameError struct{ File string }

func (e *BadNameError) Error() string {
	return e.File + ": a name is a letter, then letters, digits, - and _"
}

// ExistsError: a new file's name is a file of the folder already.
type ExistsError struct{ File string }

func (e *ExistsError) Error() string { return "`" + e.File + "` already exists in the stacks folder" }

var (
	// ErrUnknownState: not Autostart, Manual or Disabled.
	ErrUnknownState = errors.New("unknown state")
)

// NotInFolderError: the name is not a file of the folder.
type NotInFolderError struct{ File string }

func (e *NotInFolderError) Error() string {
	return "`" + e.File + "` is no longer in the stacks folder"
}

func (e *NotInFolderError) Unwrap() error { return ErrNotManaged }

// UnmanagedError: the file's state is not the app's to change, for Reason (Unmanaged*).
type UnmanagedError struct{ File, Reason string }

func (e *UnmanagedError) Error() string {
	return "the state of " + e.File + " is not the app's to change: " + e.Reason
}

// OwnStartError: the file says itself whether its containers start at boot, so it may only be
// Disabled.
type OwnStartError struct{ File string }

func (e *OwnStartError) Error() string {
	return e.File + " sets autoStart itself: it may only be Disabled"
}

// DependentsError: containers outside the file need its containers, so it cannot be Disabled
// or deleted.
type DependentsError struct {
	File  string
	Names []string
}

func (e *DependentsError) Error() string {
	verb := " needs `"
	if len(e.Names) > 1 {
		verb = " need `"
	}
	return "`" + strings.Join(e.Names, "`, `") + "`" + verb + e.File + "`"
}

// StatesFile is the name of the states' file in the folder, which the NixOS module reads.
const StatesFile = "nixdeck.json"

// states is nixdeck.json: files of the folder, each in one list at most, one in none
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

// isFile says whether a name is one of the files `nixdeck.lib.stacks` imports: every .nix but the
// hidden ones, which are not the user's (macOS's ._name.nix, an editor's).
func isFile(name string) bool {
	return strings.HasSuffix(name, ".nix") && !strings.HasPrefix(name, ".")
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
		if !e.Type().IsRegular() || !isFile(name) {
			continue
		}
		f, built := d.files[name]
		out = append(out, f.file(name, filepath.Join(d.dir, name), s.of(name), built))
	}
	return out, nil
}

func (d *Dir) Path() string { return d.dir }

// inFolder is the path of a file of the folder by its name, when it is one.
func (d *Dir) inFolder(name string) (string, error) {
	path := filepath.Join(d.dir, name)
	if strings.ContainsRune(name, filepath.Separator) || !isFile(name) {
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
	c = c.withoutDeleted()
	for _, name := range c.Create {
		if !validName.MatchString(name) {
			return &BadNameError{name}
		}
		if _, err := os.Lstat(filepath.Join(d.dir, name)); err == nil {
			return &ExistsError{name}
		}
	}
	paths := map[string]string{}
	for name := range c.Files {
		if slices.Contains(c.Create, name) {
			continue
		}
		path, err := d.inFolder(name)
		if err != nil {
			return err
		}
		paths[name] = path
	}
	if err := check(c, d.files, func(name string) error { _, err := d.inFolder(name); return err }); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		info, err := os.Stat(paths[name])
		if err != nil {
			return err
		}
		if err := atomicfile.Write(paths[name], []byte(c.Files[name]), info.Mode().Perm()); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(slices.Values(c.Create)) {
		path := filepath.Join(d.dir, name)
		if err := atomicfile.Write(path, []byte(c.Files[name]), 0o644); err != nil {
			return err
		}
		// A flake sees only the files git knows.
		if err := d.git.Track(ctx, path); err != nil {
			return err
		}
	}
	for _, name := range c.Delete {
		if err := d.git.Remove(ctx, filepath.Join(d.dir, name)); err != nil {
			return err
		}
	}
	// One made by hand and not added to git would be left out of the rebuild without a word.
	unknown, err := d.git.Unknown(ctx, d.dir)
	if err != nil {
		return err
	}
	for _, name := range unknown {
		if path, err := d.inFolder(name); err == nil {
			if err := d.git.Track(ctx, path); err != nil {
				return err
			}
		}
	}
	if len(c.States) == 0 && len(c.Delete) == 0 {
		return nil
	}
	s, err := readStates(d.dir)
	if err != nil {
		return err
	}
	// Files not in the folder (renamed or deleted by hand) go too: the rebuild would stop on
	// them.
	drop := func(n string) bool {
		_, changed := c.States[n]
		_, err := d.inFolder(n)
		return changed || err != nil
	}
	s.Disabled = slices.DeleteFunc(s.Disabled, drop)
	// Manual means nothing for a file that sets autoStart itself.
	s.Manual = slices.DeleteFunc(s.Manual, func(n string) bool { return drop(n) || d.files[n].OwnStart != "" })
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

// withoutDeleted is the changes with no text or state for the files deleted.
func (c Changes) withoutDeleted() Changes {
	out := Changes{Files: maps.Clone(c.Files), States: maps.Clone(c.States), Create: c.Create, Delete: c.Delete}
	for _, name := range c.Delete {
		delete(out.Files, name)
		delete(out.States, name)
	}
	return out
}

// check refuses a state that is unknown, a state or deletion for a file not in the folder, a
// state for a file not managed, or Disabled or deletion for a file whose containers others need,
// unless those are Disabled or deleted too. files is what the last rebuild found in them;
// inFolder refuses a name not of the folder.
func check(c Changes, files map[string]facts, inFolder func(string) error) error {
	off := map[string]bool{}
	for name, state := range c.States {
		if state == Disabled {
			for _, n := range files[name].Containers {
				off[n] = true
			}
		}
	}
	for _, name := range c.Delete {
		for _, n := range files[name].Containers {
			off[n] = true
		}
	}
	needed := func(name string) error {
		var needing []string
		for _, d := range files[name].Dependents {
			if !off[d.Name] {
				needing = append(needing, d.Name)
			}
		}
		if len(needing) > 0 {
			return &DependentsError{name, needing}
		}
		return nil
	}
	for _, name := range slices.Sorted(slices.Values(c.Delete)) {
		if err := inFolder(name); err != nil {
			return err
		}
		if err := needed(name); err != nil {
			return err
		}
	}
	states := c.States
	for _, name := range slices.Sorted(maps.Keys(states)) {
		state := states[name]
		if state != Autostart && state != Manual && state != Disabled {
			return fmt.Errorf("%s: %w", name, ErrUnknownState)
		}
		if err := inFolder(name); err != nil {
			return err
		}
		f, built := files[name]
		if built && f.Unmanaged != nil {
			return &UnmanagedError{name, f.Unmanaged.Reason}
		}
		if built && f.OwnStart != "" && state != Disabled {
			return &OwnStartError{name}
		}
		if state == Disabled {
			if err := needed(name); err != nil {
				return err
			}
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
	if err := atomicfile.Write(path, append(data, '\n'), perm); err != nil {
		return err
	}
	// A flake sees only the files git knows.
	return d.git.Track(ctx, path)
}

// Git is the repository the folder is in.
type Git interface {
	// Track adds a file git does not know yet; outside a repository it does nothing.
	Track(ctx context.Context, path string) error
	// Unknown names the files in dir git does not know yet, but those it ignores; outside a
	// repository, none.
	Unknown(ctx context.Context, dir string) ([]string, error)
	// Remove deletes a file, from git too when git knows it.
	Remove(ctx context.Context, path string) error
}

// GitCLI is git itself.
type GitCLI struct{}

// tracked runs git in the file's folder, and says whether git knows the file.
func tracked(ctx context.Context, path string) (git func(args ...string) error, known bool) {
	dir, name := filepath.Dir(path), filepath.Base(path)
	run := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_ADVICE=0")
		return cmd.CombinedOutput()
	}
	git = func(args ...string) error {
		if out, err := run(append(args, "--", name)...); err != nil {
			// On one line: the log would escape git's line breaks.
			return fmt.Errorf("git %s %s: %w: %s", args[0], name, err, strings.Join(strings.Fields(string(out)), " "))
		}
		return nil
	}
	if _, err := run("rev-parse", "--is-inside-work-tree"); err != nil {
		return nil, false
	}
	_, err := run("ls-files", "--error-unmatch", "--", name)
	return git, err == nil
}

func (GitCLI) Track(ctx context.Context, path string) error {
	git, known := tracked(ctx, path)
	if git == nil || known {
		return nil
	}
	return git("add")
}

func (GitCLI) Unknown(ctx context.Context, dir string) ([]string, error) {
	if exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Run() != nil {
		return nil, nil
	}
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "--others", "--exclude-standard", "-z").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

func (GitCLI) Remove(ctx context.Context, path string) error {
	if git, known := tracked(ctx, path); known {
		return git("rm", "-q", "-f")
	}
	return os.Remove(path)
}
