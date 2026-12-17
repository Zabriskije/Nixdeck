package nixos

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

func TestDemoRebuild(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, c := range []struct {
		name  string
		edit  string
		want  systemd.RunState
		lines string
	}{
		{"good", "{ }\n", systemd.Succeeded, "Finished"},
		{"unpaired braces", "{\n", systemd.Failed, "syntax error"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := NewDemo()
			if err := d.Apply(ctx, Changes{Files: map[string]string{"caddy.nix": c.edit}}); err != nil {
				t.Fatal(err)
			}
			run, err := d.Start(ctx)
			if err != nil || run.State != systemd.Running {
				t.Fatalf("Start() = %v, %v", run, err)
			}
			if _, err := d.Start(ctx); !errors.Is(err, ErrRunning) {
				t.Errorf("a second Start = %v, want ErrRunning", err)
			}
			_, lines, err := d.Follow(ctx, run.Started, 100)
			if err != nil {
				t.Fatal(err)
			}
			var all []string
			for last, _ := d.Last(ctx); last.State == systemd.Running; last, _ = d.Last(ctx) {
				select {
				case batch := <-lines:
					for _, e := range batch {
						all = append(all, e.Message)
					}
				case <-ctx.Done():
					t.Fatal("the rebuild did not end")
				}
			}
			if last, _ := d.Last(ctx); last.State != c.want {
				t.Errorf("ended %s, want %s", last.State, c.want)
			}
			if !strings.Contains(strings.Join(all, "\n"), c.lines) {
				t.Errorf("the output has no %q:\n%s", c.lines, strings.Join(all, "\n"))
			}
		})
	}
}
