package nixos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "containers")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	caddy := filepath.Join(dir, "caddy.nix")
	if err := os.WriteFile(caddy, []byte("{ }\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(root, "files.json")
	outside := filepath.Join(root, "flake.nix")
	sneaky := filepath.Join(dir, "..", "flake.nix")
	data := `{"docker-caddy.service": "` + caddy + `", "docker-out.service": "` + outside + `", "docker-sneaky.service": "` + sneaky + `"}`
	if err := os.WriteFile(list, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := NewFiles(dir, list)
	if err != nil {
		t.Fatal(err)
	}
	if got := files.Paths(); len(got) != 1 || got["docker-caddy.service"] != caddy {
		t.Fatalf("Paths() = %v, want only caddy's: a file outside the folder is not the app's to edit", got)
	}
	if _, err := files.Read("docker-out.service"); !errors.Is(err, ErrNotManaged) {
		t.Errorf("Read outside = %v, want ErrNotManaged", err)
	}

	if err := files.Write("docker-caddy.service", "{ x = 1; }\n"); err != nil {
		t.Fatal(err)
	}
	got, err := files.Read("docker-caddy.service")
	if err != nil || got != "{ x = 1; }\n" {
		t.Errorf("Read after Write = %q, %v", got, err)
	}
	info, err := os.Stat(caddy)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode after Write = %v, want the old one, 0640", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("the folder holds %d files after Write, want 1: no temporary left", len(entries))
	}
}
