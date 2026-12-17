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
)

// Dir is the folder of the containers' files on disk, with the file of each container declared
// there (as the NixOS module lists them).
type Dir struct {
	paths map[string]string
}

// NewFiles reads the list of files, a JSON object from service to file, and keeps those inside
// dir. The module names the folder and the files from where the flake's copy in the store starts,
// which on disk is root (see SourceRoot).
func NewFiles(root, dir, list string) (*Dir, error) {
	data, err := os.ReadFile(list)
	if err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	var all map[string]string
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	dir = onDisk(root, dir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		slog.Warn("the containers' folder is not on disk", "folder", dir)
	}
	inside := dir + string(filepath.Separator)
	paths := make(map[string]string, len(all))
	for unit, path := range all {
		if path = onDisk(root, path); strings.HasPrefix(path, inside) {
			paths[unit] = path
		}
	}
	return &Dir{paths}, nil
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

func (d *Dir) Read(unit string) (string, error) {
	path, ok := d.paths[unit]
	if !ok {
		return "", ErrNotManaged
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

// Write replaces the file whole, through a new one renamed over it, so a failure leaves the old
// one as it was. The new file keeps the old one's permissions.
func (d *Dir) Write(unit, content string) error {
	path, ok := d.paths[unit]
	if !ok {
		return ErrNotManaged
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
