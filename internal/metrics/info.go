package metrics

import (
	"bufio"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// pciIDs is where the PCI names database is, to name the GPU. The Nix package sets it to
// hwdata's; elsewhere the usual places are tried.
var pciIDs = ""

// info reads what the machine is from root.
func info(root fs.FS, gpu string) Info {
	i := Info{
		Hostname: text(root, "proc/sys/kernel/hostname"),
		OS:       osName(root),
		Kernel:   text(root, "proc/sys/kernel/osrelease"),
		GPU:      gpu,
	}
	i.CPU, i.Cores, i.Threads = processor(root)
	for _, f := range fields(root, "proc/stat") {
		if len(f) == 2 && f[0] == "btime" {
			i.Boot = time.Unix(int64(number(f[1])), 0)
		}
	}
	i.Generation, i.Rebuilt, i.Nixpkgs = generation(root)
	return i
}

// osName is the system and its version, from /etc/os-release: "NixOS 26.11".
func osName(root fs.FS) string {
	values := map[string]string{}
	for _, f := range fields(root, "etc/os-release") {
		key, value, ok := strings.Cut(strings.Join(f, " "), "=")
		if ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	if values["NAME"] != "" && values["VERSION_ID"] != "" {
		return values["NAME"] + " " + values["VERSION_ID"]
	}
	return values["PRETTY_NAME"]
}

// processor is the CPU's model, its cores and its threads, from /proc/cpuinfo.
func processor(root fs.FS) (model string, cores, threads int) {
	physical := map[string]bool{}
	var pkg string
	for _, line := range strings.Split(text(root, "proc/cpuinfo"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "processor":
			threads++
		case "model name":
			if model == "" {
				model = value
			}
		case "physical id":
			pkg = value
		case "core id":
			physical[pkg+"/"+value] = true
		}
	}
	cores = len(physical)
	// Without core ids (most ARM boards) every thread is a core.
	if cores == 0 {
		cores = threads
	}
	return model, cores, threads
}

// threads is how many processors share the machine's time.
func threads(root fs.FS) int {
	_, _, n := processor(root)
	return max(n, 1)
}

// generation finds the running NixOS generation: the system profile's link that points where
// /run/current-system does. Rebuilt is when that link was made, nixpkgs the date in the system's
// version (26.11.20261209.a349d4b).
func generation(root fs.FS) (n int, rebuilt, nixpkgs time.Time) {
	current, err := fs.ReadLink(root, "run/current-system")
	if err != nil {
		return 0, time.Time{}, time.Time{}
	}
	version := strings.Split(text(root, path.Join(strings.TrimPrefix(current, "/"), "nixos-version")), ".")
	if len(version) >= 3 {
		nixpkgs, _ = time.Parse("20060102", version[2])
	}

	const profiles = "nix/var/nix/profiles"
	entries, _ := fs.ReadDir(root, profiles)
	for _, e := range entries {
		num, ok := strings.CutPrefix(e.Name(), "system-")
		num, ok2 := strings.CutSuffix(num, "-link")
		if !ok || !ok2 {
			continue
		}
		link := path.Join(profiles, e.Name())
		if target, err := fs.ReadLink(root, link); err != nil || target != current {
			continue
		}
		n, _ = strconv.Atoi(num)
		if st, err := fs.Lstat(root, link); err == nil {
			rebuilt = st.ModTime()
		}
		break
	}
	return n, rebuilt, nixpkgs
}

// gpus names the graphics cards: their PCI ids under /sys/class/drm, looked up in the PCI names
// database. Empty without cards or without the database.
func gpus(root fs.FS) string {
	cards, _ := fs.Glob(root, "sys/class/drm/card*/device/vendor")
	type id struct{ vendor, device string }
	var ids []id
	for _, c := range cards {
		dir := path.Dir(c)
		v := strings.TrimPrefix(text(root, c), "0x")
		d := strings.TrimPrefix(text(root, path.Join(dir, "device")), "0x")
		if v != "" && d != "" {
			ids = append(ids, id{v, d})
		}
	}
	if len(ids) == 0 {
		return ""
	}

	var db fs.File
	for _, p := range []string{strings.TrimPrefix(pciIDs, "/"), "usr/share/hwdata/pci.ids", "usr/share/misc/pci.ids"} {
		if p == "" {
			continue
		}
		if f, err := root.Open(p); err == nil {
			db = f
			break
		}
	}
	if db == nil {
		return ""
	}
	defer func() { _ = db.Close() }()

	// Vendor lines start at the margin, their devices follow indented by one tab.
	vendors := map[string]string{}
	devices := map[id]string{}
	vendor := ""
	sc := bufio.NewScanner(db)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] != '\t' {
			code, name, _ := strings.Cut(line, "  ")
			vendor = code
			vendors[code] = name
			continue
		}
		if strings.HasPrefix(line, "\t\t") {
			continue
		}
		code, name, _ := strings.Cut(line[1:], "  ")
		devices[id{vendor, code}] = name
	}

	var names []string
	for _, i := range ids {
		if name := gpuName(vendors[i.vendor], devices[i]); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// gpuName makes a short name: the marketing one in brackets when there is one ("AD104 [GeForce
// RTX 4070]"), after the vendor's short name.
func gpuName(vendor, device string) string {
	if device == "" {
		return ""
	}
	if open := strings.LastIndex(device, "["); open >= 0 && strings.HasSuffix(device, "]") {
		device = device[open+1 : len(device)-1]
	}
	short := map[string]string{
		"Intel Corporation":                      "Intel",
		"Advanced Micro Devices, Inc. [AMD/ATI]": "AMD",
		"NVIDIA Corporation":                     "NVIDIA",
	}[vendor]
	if short == "" || strings.Contains(device, short) {
		return device
	}
	return short + " " + device
}
