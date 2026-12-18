package nixos

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Dir is the folder of the containers' files on disk, with the file of each container declared
// there and what each file the folder's function imports declares (as the NixOS module lists
// them).
type Dir struct {
	dir   string
	paths map[string]string
	files map[string]facts
	git   Git
	mu    sync.Mutex
}

// facts is what the last rebuild found in a file of the folder (the NixOS module's `describe`).
type facts struct {
	Containers     []string    `json:"containers"`
	Units          []string    `json:"units"`
	Group          string      `json:"group"`
	OwnStart       State       `json:"ownStart"`
	DependsOutside []string    `json:"dependsOutside"`
	Dependents     []Dependent `json:"dependents"`
	Unmanaged      *Unmanaged  `json:"unmanaged"`
}

// file is a file of the folder with what the last rebuild found in it, when built.
func (f facts) file(name, path string, state State, built bool) File {
	file := File{
		Name: name, Path: path, State: state, Built: built,
		Containers: f.Containers, Units: f.Units, Group: f.Group, OwnStart: f.OwnStart,
		Unmanaged: f.Unmanaged, DependsOutside: f.DependsOutside, Dependents: f.Dependents,
	}
	// The file says itself whether its containers start at boot: that is the state, unless off.
	if f.OwnStart != "" && state != Disabled {
		file.State = f.OwnStart
	}
	if file.Containers == nil {
		file.Containers, file.Units = []string{}, []string{}
	}
	return file
}

// NewFiles reads the list of files the NixOS module writes: each editable container's service
// and its file ("units"), and what each file of the folder declares ("folder"). It keeps the
// files inside dir. The module names the folder and the files from where the flake's copy in the
// store starts, which on disk is root (see SourceRoot).
func NewFiles(root, dir, list string, git Git) (*Dir, error) {
	data, err := os.ReadFile(list)
	if err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	var all struct {
		Units  map[string]string `json:"units"`
		Folder map[string]facts  `json:"folder"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	dir = onDisk(root, dir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		slog.Warn("the containers' folder is not on disk", "folder", dir)
	}
	inside := dir + string(filepath.Separator)
	d := &Dir{dir: dir, paths: map[string]string{}, files: map[string]facts{}, git: git}
	for unit, path := range all.Units {
		if path = onDisk(root, path); strings.HasPrefix(path, inside) {
			d.paths[unit] = path
		}
	}
	for path, f := range all.Folder {
		if path = onDisk(root, path); filepath.Dir(path) == dir {
			d.files[filepath.Base(path)] = f
		}
	}
	return d, nil
}

func onDisk(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

// SourceRoot is where the flake's copy in the store starts, on disk: the top of the git
// repository the flake is in, which may be a parent of it, or the flake itself outside git.
func SourceRoot(ctx context.Context, flake string) string {
	out, err := exec.CommandContext(ctx, "git", "-C", flake, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return filepath.Clean(flake)
	}
	return strings.TrimSpace(string(out))
}

func (d *Dir) Paths() map[string]string {
	return maps.Clone(d.paths)
}

// replace writes a file through a new one renamed over it, so a failure leaves the old one as it
// was.
func replace(path, content string, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
