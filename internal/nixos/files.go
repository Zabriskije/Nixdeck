package nixos

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// Dir is the folder of the containers' files on disk, with the file of each container declared
// there (as the NixOS module lists them).
type Dir struct {
	paths map[string]string
}

// NewFiles reads the list of files, a JSON object from service to file, and keeps those inside
// dir.
func NewFiles(dir, list string) (*Dir, error) {
	data, err := os.ReadFile(list)
	if err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	var all map[string]string
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("read the containers' files: %w", err)
	}
	root := filepath.Clean(dir) + string(filepath.Separator)
	paths := make(map[string]string, len(all))
	for unit, path := range all {
		if path = filepath.Clean(path); strings.HasPrefix(path, root) {
			paths[unit] = path
		}
	}
	return &Dir{paths}, nil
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
