package compose

import (
	"context"
	"os"
	"testing"
)

// The VM test (nix/tests/compose.nix) runs testdata/stack.nix: it must be what Convert gives for
// testdata/compose.yaml.
func TestVMFixture(t *testing.T) {
	in, err := os.ReadFile("testdata/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/stack.nix")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Convert(context.Background(), string(in), Options{Name: "x", DataDir: "/srv", Backend: "docker"})
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("testdata/stack.nix is not the conversion of compose.yaml any more: write it again. It is now\n%s", got)
	}
}
