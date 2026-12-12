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
	if len(s.Units) != len(list) {
		t.Fatalf("%d services measured, want all %d running ones", len(s.Units), len(list))
	}
	var cpu float64
	containers := 0
	for _, u := range list {
		cpu += s.Units[u.Name].CPU
		if u.Container {
			containers++
		}
	}
	if s.System.CPU < cpu {
		t.Errorf("system CPU %.2f is below the services' %.2f", s.System.CPU, cpu)
	}
	if s.Containers.Total != containers || s.Containers.Running != containers {
		t.Errorf("containers %d/%d, want %d/%d", s.Containers.Running, s.Containers.Total, containers, containers)
	}
	if s.System.Memory > s.System.MemoryTotal {
		t.Errorf("memory %d above the total %d", s.System.Memory, s.System.MemoryTotal)
	}
}
