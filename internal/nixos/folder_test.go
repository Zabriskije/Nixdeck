package nixos

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fakeGit struct{ tracked, unknown []string }

func (g *fakeGit) Unknown(context.Context, string) ([]string, error) { return g.unknown, nil }

func (g *fakeGit) Track(_ context.Context, path string) error {
	g.tracked = append(g.tracked, path)
	return nil
}

func (g *fakeGit) Remove(_ context.Context, path string) error {
	return os.Remove(path)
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
	"stack/redis.nix": {"containers": ["redis"], "group": null, "dependsOutside": [], "dependents": [{"name": "app", "file": "app.nix"}], "unmanaged": null},
	"stack/loose.nix": {"containers": ["a", "b"], "group": null, "dependsOutside": [], "dependents": [], "unmanaged": {"reason": "noGroup"}},
	"other/elsewhere.nix": {"containers": ["x"], "group": null, "dependsOutside": [], "dependents": [], "unmanaged": null}
}}`

// set applies one state.
func set(t *testing.T, d *Dir, name string, state State) error {
	t.Helper()
	return d.Apply(t.Context(), Changes{States: map[string]State{name: state}})
}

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
		switch f.Name {
		case "loose.nix":
			if f.Unmanaged == nil || f.Unmanaged.Reason != UnmanagedNoGroup {
				t.Errorf("loose.nix: unmanaged = %+v, want noGroup", f.Unmanaged)
			}
		case "redis.nix":
			if want := []Dependent{{"app", "app.nix"}}; !slices.Equal(f.Dependents, want) {
				t.Errorf("redis.nix: dependents = %+v, want %+v", f.Dependents, want)
			}
		}
	}
	if want := []string{"glance.nix", "homepage.nix", "loose.nix", "new.nix", "redis.nix"}; !slices.Equal(names, want) {
		t.Errorf("List = %v, want %v: the folder's files only", names, want)
	}

	for _, step := range []struct {
		name  string
		state State
	}{{"glance.nix", Manual}, {"homepage.nix", Manual}, {"new.nix", Disabled}} {
		if err := set(t, d, step.name, step.state); err != nil {
			t.Fatalf("set(%s, %s) = %v", step.name, step.state, err)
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
	if err := set(t, d, "homepage.nix", Disabled); err != nil {
		t.Fatal(err)
	}
	if err := set(t, d, "glance.nix", Autostart); err != nil {
		t.Fatal(err)
	}
	if err := set(t, d, "new.nix", Autostart); err != nil {
		t.Fatal(err)
	}
	if got, want := statesJSON(t, dir), "{\n  \"disabled\": [\n    \"homepage.nix\"\n  ]\n}\n"; got != want {
		t.Errorf("sysdeck.json =\n%s\nwant\n%s", got, want)
	}
}

func TestFolderRefuses(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "redis.nix", "loose.nix", "new.nix"}, list)

	var unmanaged *UnmanagedError
	if err := set(t, d, "loose.nix", Manual); !errors.As(err, &unmanaged) || unmanaged.Reason != UnmanagedNoGroup {
		t.Errorf("a file of two containers without a group: %v, want UnmanagedError noGroup", err)
	}
	var dependents *DependentsError
	if err := set(t, d, "redis.nix", Disabled); !errors.As(err, &dependents) || !slices.Equal(dependents.Names, []string{"app"}) {
		t.Errorf("Disabled with a container outside needing it: %v, want DependentsError app", err)
	}
	if err := set(t, d, "redis.nix", Manual); err != nil {
		t.Errorf("Manual with a container outside needing it: %v, want nil (it still starts it)", err)
	}
	if err := set(t, d, "new.nix", Manual); err != nil {
		t.Errorf("Manual on a file not built yet: %v, want nil (the module reads its containers)", err)
	}
	for _, name := range []string{"gone.nix", "../stack/glance.nix", "sysdeck.json"} {
		if err := set(t, d, name, Manual); !errors.Is(err, ErrNotManaged) {
			t.Errorf("set(%s) = %v, want ErrNotManaged", name, err)
		}
	}
	if err := set(t, d, "glance.nix", "off"); !errors.Is(err, ErrUnknownState) {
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

	ignored := filepath.Join(repo, "ignored.nix")
	for p, text := range map[string]string{ignored: "{ }\n", filepath.Join(repo, ".gitignore"): "ignored.nix\n"} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := (GitCLI{}).Track(ctx, ignored)
	if err == nil {
		t.Fatal("Track of an ignored file = nil, want git's error")
	}
	if msg := err.Error(); strings.Contains(msg, "\n") || strings.Contains(msg, "hint:") {
		t.Errorf("Track of an ignored file = %q, want one line without git's hints", msg)
	}
}

func TestFolderDropsGoneFiles(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "redis.nix"}, list)
	stale := `{"disabled": ["old.nix"], "manual": ["redis.nix", "renamed.nix"]}`
	if err := os.WriteFile(filepath.Join(dir, StatesFile), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := set(t, d, "glance.nix", Manual); err != nil {
		t.Fatal(err)
	}
	if got, want := statesJSON(t, dir), "{\n  \"manual\": [\n    \"glance.nix\",\n    \"redis.nix\"\n  ]\n}\n"; got != want {
		t.Errorf("sysdeck.json = %s, want %s: files no longer in the folder dropped", got, want)
	}
}

func TestFolderApply(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "redis.nix", "app.nix"}, list)
	ctx := t.Context()
	glance := filepath.Join(dir, "glance.nix")
	if err := os.Chmod(glance, 0o640); err != nil {
		t.Fatal(err)
	}

	// One refusal writes nothing: neither the files nor the states.
	err := d.Apply(ctx, Changes{
		Files:  map[string]string{"glance.nix": "{ x = 1; }\n"},
		States: map[string]State{"glance.nix": Manual, "redis.nix": Disabled},
	})
	var dependents *DependentsError
	if !errors.As(err, &dependents) || dependents.File != "redis.nix" {
		t.Fatalf("Apply = %v, want DependentsError for redis.nix", err)
	}
	if got, _ := d.Read("glance.nix"); got != "{ }\n" {
		t.Errorf("glance.nix after a refusal = %q, want it as it was", got)
	}
	if _, err := os.Stat(filepath.Join(dir, StatesFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sysdeck.json after a refusal: %v, want none", err)
	}
	if err := d.Apply(ctx, Changes{Files: map[string]string{"gone.nix": "{ }"}}); !errors.Is(err, ErrNotManaged) {
		t.Errorf("Apply to a file not in the folder = %v, want ErrNotManaged", err)
	}

	if err := d.Apply(ctx, Changes{
		Files:  map[string]string{"glance.nix": "{ x = 1; }\n"},
		States: map[string]State{"glance.nix": Manual},
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Read("glance.nix"); err != nil || got != "{ x = 1; }\n" {
		t.Errorf("Read after Apply = %q, %v", got, err)
	}
	if info, _ := os.Stat(glance); info.Mode().Perm() != 0o640 {
		t.Errorf("mode after Apply = %v, want the old one, 0640", info.Mode().Perm())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 4 {
		t.Errorf("the folder holds %d files, want 4: no temporary left", len(entries))
	}
	if got := statesJSON(t, dir); got != "{\n  \"manual\": [\n    \"glance.nix\"\n  ]\n}\n" {
		t.Errorf("sysdeck.json = %s", got)
	}
}

func TestFolderDelete(t *testing.T) {
	d, dir, _ := folder(t, []string{"glance.nix", "homepage.nix", "redis.nix", "loose.nix"}, list)
	if err := set(t, d, "glance.nix", Manual); err != nil {
		t.Fatal(err)
	}
	var dependents *DependentsError
	if err := d.Apply(t.Context(), Changes{Delete: []string{"redis.nix"}}); !errors.As(err, &dependents) {
		t.Errorf("delete redis.nix, needed by app = %v, want a DependentsError", err)
	}
	var outside *NotInFolderError
	if err := d.Apply(t.Context(), Changes{Delete: []string{"../files.json"}}); !errors.As(err, &outside) {
		t.Errorf("delete outside the folder = %v, want a NotInFolderError", err)
	}
	// An unmanaged file may go; a text or state for a file deleted is dropped.
	err := d.Apply(t.Context(), Changes{
		Delete: []string{"glance.nix", "loose.nix"},
		Files:  map[string]string{"glance.nix": "{ }"},
		States: map[string]State{"glance.nix": Disabled},
	})
	if err != nil {
		t.Fatalf("delete = %v", err)
	}
	for _, name := range []string{"glance.nix", "loose.nix"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still there: %v", name, err)
		}
	}
	if got := statesJSON(t, dir); got != "{}\n" {
		t.Errorf("sysdeck.json = %s, want glance.nix gone from it", got)
	}
}

func TestFolderCreate(t *testing.T) {
	d, dir, git := folder(t, []string{"glance.nix"}, list)
	var bad *BadNameError
	for _, name := range []string{"../x.nix", "1x.nix", "x y.nix", "x", "x.json", ".nix"} {
		if err := d.Apply(t.Context(), Changes{Create: []string{name}}); !errors.As(err, &bad) {
			t.Errorf("create %q = %v, want a BadNameError", name, err)
		}
	}
	var exists *ExistsError
	if err := d.Apply(t.Context(), Changes{Create: []string{"glance.nix"}}); !errors.As(err, &exists) {
		t.Errorf("create glance.nix = %v, want an ExistsError", err)
	}
	// Created with its text, and known to git.
	if err := d.Apply(t.Context(), Changes{Create: []string{"new-app.nix"}, Files: map[string]string{"new-app.nix": "{ }\n"}}); err != nil {
		t.Fatalf("create = %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "new-app.nix")); err != nil || string(got) != "{ }\n" {
		t.Errorf("new-app.nix = %q, %v", got, err)
	}
	if !slices.Contains(git.tracked, filepath.Join(dir, "new-app.nix")) {
		t.Errorf("tracked %v, want new-app.nix", git.tracked)
	}
}

func TestGitRemove(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	ctx := t.Context()
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	known, unknown := filepath.Join(repo, "known.nix"), filepath.Join(repo, "unknown.nix")
	for _, p := range []string{known, unknown} {
		if err := os.WriteFile(p, []byte("{ }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := (GitCLI{}).Track(ctx, known); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{known, unknown} {
		if err := (GitCLI{}).Remove(ctx, p); err != nil {
			t.Fatalf("Remove %s = %v", p, err)
		}
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still on disk", p)
		}
	}
	if out, _ := exec.Command("git", "-C", repo, "ls-files").CombinedOutput(); len(out) != 0 {
		t.Errorf("git still knows %s", out)
	}
}

func TestFolderOwnStart(t *testing.T) {
	own := `{"units": {}, "folder": {
	"stack/own.nix": {"containers": ["own"], "group": null, "ownStart": "manual", "dependsOutside": [], "dependents": [], "unmanaged": null}
}}`
	d, dir, _ := folder(t, []string{"own.nix"}, own)
	if err := os.WriteFile(filepath.Join(dir, StatesFile), []byte(`{"manual": ["own.nix"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := d.List()
	if err != nil || len(files) != 1 || files[0].State != Manual || files[0].OwnStart != Manual {
		t.Fatalf("List = %+v, %v; want own.nix Manual, from the file", files, err)
	}
	var refused *OwnStartError
	for _, state := range []State{Autostart, Manual} {
		if err := set(t, d, "own.nix", state); !errors.As(err, &refused) {
			t.Errorf("%s = %v, want an OwnStartError", state, err)
		}
	}
	if err := set(t, d, "own.nix", Disabled); err != nil {
		t.Fatalf("Disabled = %v", err)
	}
	if got := statesJSON(t, dir); got != "{\n  \"disabled\": [\n    \"own.nix\"\n  ]\n}\n" {
		t.Errorf("sysdeck.json = %s, want own.nix Disabled only", got)
	}
	if files, _ := d.List(); files[0].State != Disabled {
		t.Errorf("state = %s, want Disabled over the file's own", files[0].State)
	}
}

func TestFolderLeavesHiddenFilesAlone(t *testing.T) {
	d, dir, git := folder(t, []string{"glance.nix", "._glance.nix", ".old.nix"}, list)
	files, err := d.List()
	if err != nil || len(files) != 1 || files[0].Name != "glance.nix" {
		t.Errorf("List = %+v, %v; want glance.nix only", files, err)
	}
	var outside *NotInFolderError
	if _, err := d.Read("._glance.nix"); !errors.As(err, &outside) {
		t.Errorf("Read = %v, want a NotInFolderError", err)
	}
	// A state one had goes: the module would stop on it.
	if err := os.WriteFile(filepath.Join(dir, StatesFile), []byte(`{"disabled": [".old.nix"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	git.unknown = []string{".old.nix", "glance.nix", "notes.txt"}
	if err := set(t, d, "glance.nix", Manual); err != nil {
		t.Fatal(err)
	}
	if got := statesJSON(t, dir); strings.Contains(got, ".old.nix") {
		t.Errorf("sysdeck.json = %s, want no .old.nix", got)
	}
	// Of those git does not know, only the folder's.
	if want := []string{filepath.Join(dir, "glance.nix"), filepath.Join(dir, StatesFile)}; !slices.Equal(git.tracked, want) {
		t.Errorf("tracked %v, want %v", git.tracked, want)
	}
}

func TestRebuildTracksFilesMadeByHand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	d, dir, _ := folder(t, []string{"glance.nix", "ignored.nix", "with space.nix"}, list)
	d.git = GitCLI{}
	// Outside a repository there is nothing to do.
	if err := d.Apply(t.Context(), Changes{}); err != nil {
		t.Fatalf("outside a repository: %v", err)
	}
	if out, err := exec.Command("git", "init", "-q", filepath.Dir(dir)).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored.nix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lib", "helper.nix"), []byte("{ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply(t.Context(), Changes{}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", dir, "ls-files").Output()
	if want := "glance.nix\nwith space.nix\n"; err != nil || string(out) != want {
		t.Errorf("git knows %q, %v; want %q", out, err, want)
	}
}
