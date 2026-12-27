package metrics

import (
	"io/fs"
	"path"
	"strings"
)

// The cgroup tree: where systemd puts each service's processes, and the kernel counts what they use.

const cgroupRoot = "sys/fs/cgroup"

// groups finds the services' and scopes' cgroups, by name. Only slices are walked into: what
// lies below a service or scope is counted in its totals already.
func groups(root fs.FS) map[string]string {
	out := map[string]string{}
	_ = fs.WalkDir(root, cgroupRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == cgroupRoot {
			return nil
		}
		name := d.Name()
		switch {
		case strings.HasPrefix(name, "user@") && strings.HasSuffix(name, ".service"):
			// A user's own systemd: the containers of a rootless Podman are in its scopes.
			return nil
		case strings.HasSuffix(name, ".service") && strings.Contains(p, "/user@"):
			// A service of a user is never the system's of the same name.
		case strings.HasSuffix(name, ".slice"):
			return nil
		case strings.HasSuffix(name, ".service"), strings.HasSuffix(name, ".scope"):
			if _, seen := out[name]; !seen {
				out[name] = p
			}
		}
		return fs.SkipDir
	})
	return out
}

// within finds the cgroup below dir whose name holds id: a container an engine put inside its
// service's own cgroup.
func within(root fs.FS, dir, id string) string {
	found := ""
	_ = fs.WalkDir(root, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return fs.SkipAll
		}
		if d.IsDir() && strings.Contains(d.Name(), id) {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// reading is what a cgroup has used so far.
type reading struct {
	// cpu is the processor time in microseconds.
	cpu    uint64
	memory uint64
	// disk is nil when the kernel does not count it for this cgroup.
	disk *counter
}

func readGroup(root fs.FS, dir string) (reading, bool) {
	stat := keyed(root, path.Join(dir, "cpu.stat"))
	if stat == nil {
		return reading{}, false
	}
	r := reading{cpu: stat["usage_usec"]}
	// The page cache the kernel can drop at once is not counted, as `docker stats` does.
	current := number(text(root, path.Join(dir, "memory.current")))
	inactive := keyed(root, path.Join(dir, "memory.stat"))["inactive_file"]
	if inactive < current {
		r.memory = current - inactive
	}
	if lines := fields(root, path.Join(dir, "io.stat")); lines != nil {
		r.disk = &counter{}
		for _, f := range lines {
			for _, kv := range f[1:] {
				key, value, _ := strings.Cut(kv, "=")
				switch key {
				case "rbytes":
					r.disk.in += number(value)
				case "wbytes":
					r.disk.out += number(value)
				}
			}
		}
	}
	return r, true
}

// firstProcess is one process of the cgroup or the ones below it, to read its network from.
func firstProcess(root fs.FS, dir string) string {
	pid := ""
	_ = fs.WalkDir(root, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || pid != "" {
			return fs.SkipAll
		}
		if d.Name() == "cgroup.procs" {
			if lines := fields(root, p); len(lines) > 0 && len(lines[0]) > 0 {
				pid = lines[0][0]
				return fs.SkipAll
			}
		}
		return nil
	})
	return pid
}
