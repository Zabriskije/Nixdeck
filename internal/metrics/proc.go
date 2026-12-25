package metrics

import (
	"bufio"
	"bytes"
	"io/fs"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Readers of the kernel's files under /proc and /sys, from the root given as an fs.FS.

// fields reads name and gives its lines split on spaces; nil if it cannot be read.
func fields(root fs.FS, name string) [][]string {
	data, err := fs.ReadFile(root, name)
	if err != nil {
		return nil
	}
	var out [][]string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		out = append(out, strings.Fields(sc.Text()))
	}
	return out
}

// keyed reads a file of "key value" lines (cpu.stat, memory.stat), or "key: value" ones
// (meminfo), into numbers.
func keyed(root fs.FS, name string) map[string]uint64 {
	lines := fields(root, name)
	if lines == nil {
		return nil
	}
	out := map[string]uint64{}
	for _, f := range lines {
		if len(f) >= 2 {
			out[strings.TrimSuffix(f[0], ":")] = number(f[1])
		}
	}
	return out
}

// text is the file's content without the end of line; empty if it cannot be read.
func text(root fs.FS, name string) string {
	data, err := fs.ReadFile(root, name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func number(s string) uint64 {
	n, _ := strconv.ParseUint(s, 10, 64)
	return n
}

func exists(root fs.FS, name string) bool {
	_, err := fs.Stat(root, name)
	return err == nil
}

// counter is a pair of totals that only grow: read and written, received and sent.
type counter struct{ in, out uint64 }

// cpuTimes is /proc/stat's first line: all the time the processors spent, and the idle part of it.
// Both are 0 when it cannot be read.
func cpuTimes(root fs.FS) (total, idle uint64) {
	for _, f := range fields(root, "proc/stat") {
		if len(f) < 9 || f[0] != "cpu" {
			continue
		}
		// user nice system idle iowait irq softirq steal; guest time is already in user.
		for i, v := range f[1:9] {
			n := number(v)
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
		}
		return total, idle
	}
	return 0, 0
}

// memory is how much of the memory is in use and the total, from /proc/meminfo. Both are 0 when
// it cannot be read.
func memory(root fs.FS) (used, total uint64) {
	m := keyed(root, "proc/meminfo")
	total = m["MemTotal"] * 1024
	if avail := m["MemAvailable"] * 1024; avail <= total {
		used = total - avail
	}
	return used, total
}

// disks is the bytes read and written by the physical disks, from /proc/diskstats. A disk is
// physical when /sys/block has a device behind it: loop, zram and device-mapper ones are left
// out, and partitions are not in /sys/block. ok is false when the file cannot be read.
func disks(root fs.FS) (c counter, ok bool) {
	lines := fields(root, "proc/diskstats")
	for _, f := range lines {
		if len(f) < 10 || !exists(root, path.Join("sys/block", f[2], "device")) {
			continue
		}
		// Sectors are 512 bytes here whatever the disk's own size.
		c.in += number(f[5]) * 512
		c.out += number(f[9]) * 512
	}
	return c, lines != nil
}

// network is the bytes received and sent, from the net/dev file given (/proc/net/dev, or a
// process's own for its network). With physical, only interfaces with a device behind them
// count: bridges, veths and tunnels repeat traffic the real ones already carry. ok is false when
// the file cannot be read.
func network(root fs.FS, name string, physical bool) (c counter, ok bool) {
	lines := fields(root, name)
	for _, f := range lines {
		if len(f) < 10 || !strings.HasSuffix(f[0], ":") {
			continue
		}
		iface := strings.TrimSuffix(f[0], ":")
		if iface == "lo" || physical && !exists(root, path.Join("sys/class/net", iface, "device")) {
			continue
		}
		c.in += number(f[1])
		c.out += number(f[9])
	}
	return c, lines != nil
}

// cpuSensors are the drivers that read the processor's temperature: Intel's, AMD's (and one from
// outside the kernel) and the ARM boards'.
var cpuSensors = []string{"coretemp", "k10temp", "zenpower", "cpu_thermal"}

// noLimit is where a sensor's limit, in °C, stops being one: some write the highest number they
// can when they have none (an NVMe disk 65262).
const noLimit = 200

// temperature is the processor's, in °C, and its limit: always the same sensors, so the limit does
// not change with whichever is the hottest. The hottest of all when none is the processor's.
func temperature(root fs.FS) (temp, limit *float64) {
	names, _ := fs.Glob(root, "sys/class/hwmon/*/temp*_input")
	var cpu []string
	for _, n := range names {
		if slices.Contains(cpuSensors, text(root, path.Join(path.Dir(n), "name"))) {
			cpu = append(cpu, n)
		}
	}
	if temp, limit = hottest(root, cpu); temp != nil {
		return temp, limit
	}
	return hottest(root, names)
}

// hottest is the highest temperature among the sensors names, and that sensor's limit: its
// critical temperature, or its highest without one. Nil without sensors, or without a limit.
func hottest(root fs.FS, names []string) (temp, limit *float64) {
	top := math.Inf(-1)
	for _, n := range names {
		v, ok := celsius(root, n)
		if !ok || v <= top {
			continue
		}
		top = v
		limit = nil
		base := strings.TrimSuffix(n, "_input")
		for _, suffix := range []string{"_crit", "_max"} {
			if l, ok := celsius(root, base+suffix); ok && l > 0 && l < noLimit {
				limit = &l
				break
			}
		}
	}
	if math.IsInf(top, -1) {
		return nil, nil
	}
	return &top, limit
}

// celsius reads a sensor's file, which counts thousandths of a degree.
func celsius(root fs.FS, name string) (float64, bool) {
	v, err := strconv.ParseFloat(text(root, name), 64)
	return v / 1000, err == nil
}
