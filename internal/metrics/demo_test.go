package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

func TestDemoAddsUpTheServices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	units := systemd.NewDemo(ctx, time.Hour)
	s, err := NewDemo(ctx, units, time.Hour).Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}

	list, _ := units.Units(ctx)
	var running int
	for _, u := range list {
		if u.ActiveState == "active" {
			running++
		}
	}
	if len(s.Units) != running {
		t.Fatalf("%d services measured, want all %d running ones", len(s.Units), running)
	}
	var cpu float64
	for _, u := range list {
		cpu += s.Units[u.Name].CPU
	}
	if s.System.CPU < cpu {
		t.Errorf("system CPU %.2f is below the services' %.2f", s.System.CPU, cpu)
	}
	if s.Containers.Total != len(list) || s.Containers.Running != running {
		t.Errorf("containers %d/%d, want %d/%d", s.Containers.Running, s.Containers.Total, running, len(list))
	}
	if s.System.Memory > s.System.MemoryTotal {
		t.Errorf("memory %d above the total %d", s.System.Memory, s.System.MemoryTotal)
	}
}
