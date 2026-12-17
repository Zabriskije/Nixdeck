package nixos

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

type fakeGit struct{ tracked []string }

func (g *fakeGit) Track(_ context.Context, path string) error {
	g.tracked = append(g.tracked, path)
	return nil
}

// folder makes a folder with the files given, and the module's list of what the last rebuild
// found in them.
func folder(t *testing.T, names []string, list string) (*Dir, string, *fakeGit) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "stack")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{ }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "files.json")
	if err := os.WriteFile(path, []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	git := &fakeGit{}
	d, err := NewFiles(root, "stack", path, git)
	if err != nil {
		t.Fatal(err)
	}
	return d, dir, git
}

const list = `{"units": {}, "folder": {
	"stack/glance.nix": {"containers": ["glance"], "group": null, "dependsOutside": [], "dependents": [], "unmanaged": null},
	"stack/homepage.nix": {"containers": ["web", "db"], "group": "homepage", "dependsOutside": [], "dependents": [], "unmanaged": null},
	"stack/redis.nix": {"containers": ["redis"], "group": null, "dependsOutside": [], "dependents": ["app"], "unmanaged": null},
	"stack/loose.nix": {"containers": ["a", "b"], "group": null, "dependsOutside": [], "dependents": [], "unmanaged": "noGroup"},
	"other/elsewhere.nix": {"containers": ["x"], "group": null, "dependsOutside": [], "dependents": [], "unmanaged": null}
}}`

func statesJSON(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, StatesFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFolderStates(t *testing.T) {
	d, dir, git := folder(t, []string{"glance.nix", "homepage.nix", "redis.nix", "loose.nix", "new.nix"}, list)
	ctx := t.Context()

	files, err := d.List()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
		if f.State != Autostart {
			t.Errorf("%s without sysdeck.json: %s, want autostart", f.Name, f.State)
		}
		if f.Built != (f.Name != "new.nix") {
			t.Errorf("%s: built = %v", f.Name, f.Built)
		}
	}
	if want := []string{"glance.nix", "homepage.nix", "loose.nix", "new.nix", "redis.nix"}; !slices.Equal(names, want) {
		t.Errorf("List = %v, want %v: the folder's files only", names, want)
	}

	for _, step := range []struct {
		name  string
		state State
	}{{"glance.nix", Manual}, {"homepage.nix", Manual}, {"new.nix", Disabled}} {
		if err := d.SetState(ctx, step.name, step.state); err != nil {
			t.Fatalf("SetState(%s, %s) = %v", step.name, step.state, err)
		}
	}
	want := `{
  "disabled": [
    "new.nix"
  ],
  "manual": [
    "glance.nix",
    "homepage.nix"
  ]
}
`
	if got := statesJSON(t, dir); got != want {
		t.Errorf("sysdeck.json =\n%s\nwant\n%s", got, want)
	}
	if len(git.tracked) == 0 || git.tracked[0] != filepath.Join(dir, StatesFile) {
		t.Errorf("git tracked %v, want sysdeck.json", git.tracked)
	}

	files, _ = d.List()
	for _, f := range files {
		wantState := map[string]State{"glance.nix": Manual, "homepage.nix": Manual, "new.nix": Disabled}[f.Name]
		if wantState == "" {
			wantState = Autostart
		}
		if f.State != wantState {
			t.Errorf("%s: %s, want %s", f.Name, f.State, wantState)
		}
	}

	// One list at most: a file Disabled leaves "manual".
	if err := d.SetState(ctx, "homepage.nix", Disabled); err != nil {
		t.Fatal(err)
	}
	if err := d.SetState(ctx, "glance.nix", Autostart); err != nil {
		t.Fatal(err)
	}
	if err := d.SetState(ctx, "new.nix", Autostart); err != nil {
		t.Fatal(err)
	}
	if got, want := statesJSON(t, dir), "{\n  \"disabled\": [\n    \"homepage.nix\"\n  ]\n}\n"; got != want {
		t.Errorf("sysdeck.json =\n%s\nwant\n%s", got, want)
	}
}

func TestFolderRefuses(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "redis.nix", "loose.nix", "new.nix"}, list)
	ctx := t.Context()

	var unmanaged *UnmanagedError
	if err := d.SetState(ctx, "loose.nix", Manual); !errors.As(err, &unmanaged) || unmanaged.Reason != UnmanagedNoGroup {
		t.Errorf("a file of two containers without a group: %v, want UnmanagedError noGroup", err)
	}
	var dependents *DependentsError
	if err := d.SetState(ctx, "redis.nix", Disabled); !errors.As(err, &dependents) || !slices.Equal(dependents.Names, []string{"app"}) {
		t.Errorf("Disabled with a container outside needing it: %v, want DependentsError app", err)
	}
	if err := d.SetState(ctx, "redis.nix", Manual); err != nil {
		t.Errorf("Manual with a container outside needing it: %v, want nil (it still starts it)", err)
	}
	if err := d.SetState(ctx, "new.nix", Manual); err != nil {
		t.Errorf("Manual on a file not built yet: %v, want nil (the module reads its containers)", err)
	}
	for _, name := range []string{"gone.nix", "../stack/glance.nix", "sysdeck.json"} {
		if err := d.SetState(ctx, name, Manual); !errors.Is(err, ErrNotManaged) {
			t.Errorf("SetState(%s) = %v, want ErrNotManaged", name, err)
		}
	}
	if err := d.SetState(ctx, "glance.nix", "off"); !errors.Is(err, ErrUnknownState) {
		t.Errorf("an unknown state: %v", err)
	}
	if got := statesJSON(t, dir); got != "{\n  \"manual\": [\n    \"new.nix\",\n    \"redis.nix\"\n  ]\n}\n" {
		t.Errorf("sysdeck.json after the refusals = %s, want only new.nix and redis.nix Manual", got)
	}
}

func TestGitTrack(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	ctx := t.Context()
	outside := filepath.Join(t.TempDir(), StatesFile)
	if err := os.WriteFile(outside, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (GitCLI{}).Track(ctx, outside); err != nil {
		t.Errorf("Track outside a repository = %v, want nil", err)
	}

	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	path := filepath.Join(repo, StatesFile)
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := (GitCLI{}).Track(ctx, path); err != nil {
			t.Fatalf("Track = %v", err)
		}
	}
	if out, err := exec.Command("git", "-C", repo, "ls-files", "--error-unmatch", StatesFile).CombinedOutput(); err != nil {
		t.Errorf("sysdeck.json not tracked after Track: %s", out)
	}
}

func TestFolderDropsGoneFiles(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "redis.nix"}, list)
	stale := `{"disabled": ["old.nix"], "manual": ["redis.nix", "renamed.nix"]}`
	if err := os.WriteFile(filepath.Join(dir, StatesFile), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.SetState(t.Context(), "glance.nix", Manual); err != nil {
		t.Fatal(err)
	}
	if got, want := statesJSON(t, dir), "{\n  \"manual\": [\n    \"glance.nix\",\n    \"redis.nix\"\n  ]\n}\n"; got != want {
		t.Errorf("sysdeck.json = %s, want %s: files no longer in the folder dropped", got, want)
	}
}
