package nixos

import (
	"os"
	"os/exec"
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
	list := filepath.Join(root, "files.json")
	// As the module names them: from where the flake's copy in the store starts.
	data := `{"units": {"docker-caddy.service": "containers/caddy.nix", "docker-out.service": "flake.nix", "docker-sneaky.service": "containers/../flake.nix"}}`
	if err := os.WriteFile(list, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := NewFiles(root, "containers", list, &fakeGit{})
	if err != nil {
		t.Fatal(err)
	}
	if got := files.Paths(); len(got) != 1 || got["docker-caddy.service"] != caddy {
		t.Fatalf("Paths() = %v, want only caddy's: a file outside the folder is not the app's to edit", got)
	}
}

func TestSourceRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := t.TempDir()
	flake := filepath.Join(repo, "nixos")
	if err := os.Mkdir(flake, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := SourceRoot(t.Context(), flake); got != flake {
		t.Errorf("outside git: SourceRoot = %q, want the flake, %q", got, flake)
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	// The temporary folder may sit behind a link (macOS): git names the real one.
	want, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := SourceRoot(t.Context(), flake); got != want {
		t.Errorf("flake in a subfolder of its repository: SourceRoot = %q, want the repository, %q", got, want)
	}
}
