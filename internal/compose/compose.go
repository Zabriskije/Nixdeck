// Package compose turns a Docker Compose file into a Nix file of oci-containers: one container
// alone, or a group of them under one target, as the app's folder reads them. Compose's own
// library reads the file; what has no Nix counterpart is refused, named, never dropped quietly.
package compose

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	interp "github.com/compose-spec/compose-go/v2/interpolation"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/template"
	"github.com/compose-spec/compose-go/v2/types"
)

// Options is what a conversion needs beside the text.
type Options struct {
	// Name is the project's when the file names none: the Nix file's.
	Name string
	// DataDir is where the projects' data go: a relative path starts from DataDir/<project>.
	DataDir string
	// Backend runs the containers: docker or podman, as virtualisation.oci-containers.backend.
	Backend string
}

// Convert gives the Nix file for a Compose file's text, or why it cannot. Every error is about
// the text, said to the user.
func Convert(ctx context.Context, text string, o Options) (string, error) {
	if c, ok, err := fromRun(text); ok {
		if err != nil {
			return "", err
		}
		text = c
	}
	details := types.ConfigDetails{
		ConfigFiles: []types.ConfigFile{{Filename: "compose.yaml", Content: []byte(text)}},
		// No variable comes from the server's environment: those the file uses take their
		// default, or stop the conversion.
		Environment: types.Mapping{},
	}
	strict := func(o *loader.Options) {
		o.Interpolate = &interp.Options{LookupValue: details.LookupEnv, Substitute: substitute}
		// env_file and label_file are read when the container starts, not now: their contents
		// would end up in the Nix file.
		o.SkipResolveEnvironment = true
		o.SkipResolveLabels = true
		o.SkipInclude = true
		o.Profiles = []string{"*"}
	}

	// The file as written, for the fields it uses; then with its variables, for its name.
	model := func(interpolate bool) (map[string]any, error) {
		m, err := loader.LoadModelWithContext(ctx, details, strict, func(o *loader.Options) {
			o.SkipInterpolation = !interpolate
			o.SkipNormalization = true
			o.ResolvePaths = false
			o.SkipValidation = true
		})
		if err != nil {
			return nil, errors.New(clean(err))
		}
		return m, nil
	}
	raw, err := model(false)
	if err != nil {
		return "", err
	}
	if err := supported(raw); err != nil {
		return "", err
	}
	if raw, err = model(true); err != nil {
		return "", err
	}
	project := o.Name
	if n, _ := raw["name"].(string); n != "" {
		project = n
	}
	project = loader.NormalizeProjectName(project)
	if project == "" {
		return "", errors.New("the project needs a name: set `name` in the file, starting with a letter or a digit")
	}

	details.WorkingDir = filepath.Join(o.DataDir, project)
	p, err := loader.LoadWithContext(ctx, details, strict, func(lo *loader.Options) {
		lo.SetProjectName(project, true)
	})
	if err != nil {
		return "", errors.New(clean(err))
	}
	if len(p.Services) == 0 {
		return "", errors.New("the file has no services")
	}
	c := converter{p: p, backend: o.Backend, names: map[string]string{}}
	return c.convert()
}

// clean drops the made-up file's name from the library's errors.
func clean(err error) string {
	msg := err.Error()
	for _, prefix := range []string{"validating compose.yaml: ", "compose.yaml: "} {
		msg = strings.TrimPrefix(msg, prefix)
	}
	return msg
}

// substitute replaces the file's variables as Compose does, but a variable with no value and no
// default stops the conversion rather than becoming empty.
func substitute(s string, m template.Mapping) (string, error) {
	return template.SubstituteWithOptions(s, m, template.WithoutLogging,
		template.WithReplacementFunction(func(sub string, m template.Mapping, cfg *template.Config) (string, error) {
			v, applied, err := template.DefaultReplacementAppliedFunc(sub, m, cfg)
			if err == nil && !applied {
				name := strings.Trim(sub, "${}")
				return "", fmt.Errorf("`%s` has no value: write it in the file, or give it a default, `${%s:-value}`", name, name)
			}
			return v, err
		}))
}

// The fields converted, per kind of object; `x-` ones are anyone's and left out. A field of the
// service map to true has its own check of what it holds, in the conversion.
var (
	topFields     = set("name", "version", "services", "networks", "volumes", "secrets", "configs")
	serviceFields = set(
		"annotations", "attach", "cap_add", "cap_drop", "command", "configs", "container_name",
		"cpu_shares", "cpus", "cpuset", "depends_on", "deploy", "devices", "dns", "dns_opt",
		"dns_search", "domainname", "entrypoint", "env_file", "environment", "expose",
		"extra_hosts", "gpus", "group_add", "healthcheck", "hostname", "image", "init", "ipc", "labels",
		"links", "log_driver", "log_opt", "logging", "mac_address", "mem_limit", "mem_reservation",
		"mem_swappiness", "memswap_limit", "network_mode", "networks", "oom_kill_disable",
		"oom_score_adj", "pid", "pids_limit", "platform", "ports", "privileged", "profiles",
		"pull_policy", "read_only", "restart", "runtime", "scale", "secrets", "security_opt",
		"shm_size", "stdin_open", "stop_grace_period", "stop_signal", "sysctls", "tmpfs", "tty",
		"ulimits", "user", "userns_mode", "uts", "volumes", "volumes_from", "working_dir",
	)
	deployFields    = set("resources", "replicas", "mode")
	resourcesFields = set("limits", "reservations")
	limitsFields    = set("cpus", "memory", "pids")
	reserveFields   = set("memory", "devices")
	networkFields   = set("name", "driver", "driver_opts", "external", "internal", "attachable", "labels", "ipam", "enable_ipv4", "enable_ipv6")
	volumeFields    = set("name", "driver", "driver_opts", "external", "labels")
	fileFields      = set("name", "file", "external", "environment", "content")
)

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// supported says which fields of the file the conversion does not know, if any.
func supported(raw map[string]any) error {
	var not []string
	var build bool
	check := func(m any, known map[string]bool, field, where string) {
		obj, _ := m.(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			if !known[k] && !strings.HasPrefix(k, "x-") {
				not = append(not, "`"+field+k+"`"+where)
				build = build || k == "build"
			}
		}
	}
	check(raw, topFields, "", "")
	services, _ := raw["services"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(services)) {
		in := " in `" + name + "`"
		s, _ := services[name].(map[string]any)
		check(s, serviceFields, "", in)
		if d, ok := s["deploy"].(map[string]any); ok {
			check(d, deployFields, "deploy.", in)
			if r, ok := d["resources"].(map[string]any); ok {
				check(r, resourcesFields, "deploy.resources.", in)
				check(r["limits"], limitsFields, "deploy.resources.limits.", in)
				check(r["reservations"], reserveFields, "deploy.resources.reservations.", in)
			}
		}
	}
	for _, kind := range []struct {
		key   string
		known map[string]bool
	}{{"networks", networkFields}, {"volumes", volumeFields}, {"secrets", fileFields}, {"configs", fileFields}} {
		objs, _ := raw[kind.key].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(objs)) {
			check(objs[name], kind.known, "", " in the "+strings.TrimSuffix(kind.key, "s")+" `"+name+"`")
		}
	}
	if len(not) == 0 {
		return nil
	}
	msg := unsupported(not)
	if build {
		msg += ". Instead of `build`, set `image` to the image the project publishes"
	}
	return errors.New(msg)
}

// unsupported says what the conversion cannot take, all at once, and what to do.
func unsupported(not []string) string {
	are, them := " are", "them"
	if len(not) == 1 {
		are, them = " is", "it"
	}
	return strings.Join(not, ", ") + are + " not supported: remove " + them + ", then add what is missing by hand in the Nix file"
}

type converter struct {
	p       *types.Project
	backend string
	// names is each service's container.
	names map[string]string
	// aliases are the other names `links` give a service.
	aliases map[string][]string
	// target is the group's, when the file declares more than one container.
	target string
	// lib and config are what the file takes as arguments.
	lib, config bool
	// networks and volumes are those to create, by name, with the command that creates them.
	networks, volumes map[string][]string
}

func (c *converter) convert() (string, error) {
	services := slices.Sorted(maps.Keys(c.p.Services))
	for _, s := range services {
		switch {
		case c.p.Services[s].ContainerName != "":
			c.names[s] = c.p.Services[s].ContainerName
		case len(services) == 1:
			c.names[s] = c.p.Name
		default:
			c.names[s] = c.p.Name + "-" + s
		}
	}
	if len(services) > 1 {
		c.target = c.p.Name
	}
	c.aliases = map[string][]string{}
	for _, s := range services {
		for _, link := range c.p.Services[s].Links {
			if to, alias, ok := strings.Cut(link, ":"); ok && alias != to {
				c.aliases[to] = append(c.aliases[to], alias)
			}
		}
	}
	c.networks = map[string][]string{}
	c.volumes = map[string][]string{}

	containers := &attrs{path: true}
	units := &attrs{path: true}
	for _, s := range services {
		container, unit, err := c.service(c.p.Services[s])
		if err != nil {
			return "", err
		}
		containers.set(container, c.names[s])
		if !unit.empty() {
			units.set(unit, c.unit(c.names[s]))
		}
	}
	for _, kind := range []struct {
		name  string
		made  map[string][]string
		erase bool
	}{{"network", c.networks, true}, {"volume", c.volumes, false}} {
		for _, n := range slices.Sorted(maps.Keys(kind.made)) {
			units.set(c.maker(kind.name, n, kind.made[n], kind.erase), c.backend+"-"+kind.name+"-"+n)
		}
	}

	top := &attrs{}
	top.set(containers, "virtualisation", "oci-containers", "containers")
	if !units.empty() {
		top.set(units, "systemd", "services")
	}
	if c.target != "" {
		top.set([]any{"multi-user.target"}, "systemd", "targets", c.target, "wantedBy")
	}

	var args []string
	if c.config {
		args = append(args, "config")
	}
	if c.lib {
		args = append(args, "lib")
	}
	var b strings.Builder
	b.WriteString("{ " + strings.Join(append(args, "..."), ", ") + " }:\n")
	write(&b, top, 0)
	b.WriteString("\n")
	return b.String(), nil
}

// unit is a container's systemd service.
func (c *converter) unit(container string) string { return c.backend + "-" + container }

// maker is the service that creates a network or volume before its containers start, and, for a
// network, removes it once they stop.
func (c *converter) maker(kind, n string, create []string, erase bool) *attrs {
	c.config = true
	bin := "${config.virtualisation." + c.backend + ".package}/bin/" + c.backend
	run := func(args ...string) string { return bin + inString(" "+shellJoin(args)) }
	unit := &attrs{path: true}
	svc := unit.at("serviceConfig")
	svc.set("oneshot", "Type")
	svc.set(true, "RemainAfterExit")
	if erase {
		svc.set(expr(`"`+run(kind, "rm", "-f", n)+`"`), "ExecStop")
	}
	made := run(kind, "inspect", n) + " || " + run(append([]string{kind, "create"}, create...)...)
	unit.set(expr(`"`+made+`"`), "script")
	c.inGroup(unit)
	return unit
}

// inGroup puts a service in the group's target, if there is one.
func (c *converter) inGroup(unit *attrs) {
	if c.target == "" {
		return
	}
	unit.set([]any{c.target + ".target"}, "partOf")
	unit.set([]any{c.target + ".target"}, "wantedBy")
}

// service gives a service's container, and what its systemd service needs beside the defaults.
func (c *converter) service(s types.ServiceConfig) (*attrs, *attrs, error) {
	wrong := func(format string, a ...any) error {
		return fmt.Errorf("`%s`: "+format, append([]any{s.Name}, a...)...)
	}
	k := &attrs{}
	unit := &attrs{path: true}
	var extra []string
	flag := func(f string, v any) {
		if v == nil {
			extra = append(extra, "--"+f)
		} else {
			extra = append(extra, fmt.Sprintf("--%s=%v", f, v))
		}
	}

	if s.Image == "" {
		return nil, nil, wrong("no `image`: give the image to run")
	}
	k.set(s.Image, "image")
	switch s.PullPolicy {
	case "", "missing", "if_not_present":
	case "always", "never":
		k.set(s.PullPolicy, "pull")
	default:
		return nil, nil, wrong("`pull_policy: %s` is not supported: use `always`, `missing` or `never`", s.PullPolicy)
	}

	cmd := []string(s.Command)
	if len(s.Entrypoint) > 0 {
		k.set(s.Entrypoint[0], "entrypoint")
		cmd = append(slices.Clone(s.Entrypoint[1:]), cmd...)
	}
	if len(cmd) > 0 {
		k.set(list(cmd), "cmd")
	}

	if len(s.Environment) > 0 {
		env := &attrs{}
		for _, n := range slices.Sorted(maps.Keys(s.Environment)) {
			v := s.Environment[n]
			if v == nil {
				return nil, nil, wrong("`%s` takes its value from the shell, which a Nix file has not: write it in, `%s=value`", n, n)
			}
			env.set(*v, n)
		}
		k.set(env, "environment")
	}
	if len(s.EnvFiles) > 0 {
		var files []string
		for _, f := range s.EnvFiles {
			files = append(files, f.Path)
		}
		k.set(list(files), "environmentFiles")
	}

	var ports []string
	for _, p := range s.Ports {
		ports = append(ports, port(p))
	}
	if len(ports) > 0 {
		k.set(list(ports), "ports")
	}
	for _, e := range s.Expose {
		flag("expose", e)
	}

	volumes, tmpfs, after, err := c.mounts(s)
	if err != nil {
		return nil, nil, wrong("%s", err)
	}
	if len(volumes) > 0 {
		k.set(list(volumes), "volumes")
	}
	if !tmpfs.empty() {
		k.set(tmpfs, "tmpFs")
	}
	for _, from := range s.VolumesFrom {
		name, mode, _ := strings.Cut(from, ":")
		if other, ok := strings.CutPrefix(name, "container:"); ok {
			name = other
		} else if c.names[name] != "" {
			name = c.names[name]
		}
		if mode != "" {
			name += ":" + mode
		}
		flag("volumes-from", name)
	}

	if s.User != "" {
		k.set(s.User, "user")
	}
	if s.WorkingDir != "" {
		k.set(s.WorkingDir, "workdir")
	}
	if s.Hostname != "" {
		k.set(s.Hostname, "hostname")
	}
	if s.DomainName != "" {
		flag("domainname", s.DomainName)
	}
	if len(s.Labels) > 0 {
		labels := &attrs{}
		for _, n := range slices.Sorted(maps.Keys(s.Labels)) {
			labels.set(s.Labels[n], n)
		}
		k.set(labels, "labels")
	}
	// A service linked to starts first, as one depended on.
	needed := slices.Collect(maps.Keys(s.DependsOn))
	for _, link := range s.Links {
		to, _, _ := strings.Cut(link, ":")
		needed = append(needed, to)
	}
	if len(needed) > 0 {
		var deps []string
		for _, d := range slices.Compact(slices.Sorted(slices.Values(needed))) {
			deps = append(deps, c.names[d])
		}
		k.set(list(deps), "dependsOn")
	}

	if len(s.CapAdd)+len(s.CapDrop) > 0 {
		caps := &attrs{}
		for _, cap := range s.CapAdd {
			caps.set(true, strings.TrimPrefix(cap, "CAP_"))
		}
		for _, cap := range s.CapDrop {
			caps.set(false, strings.TrimPrefix(cap, "CAP_"))
		}
		k.set(caps, "capabilities")
	}
	var devices []string
	for _, d := range s.Devices {
		dev := d.Source + ":" + either(d.Target, d.Source)
		if d.Permissions != "" && d.Permissions != "rwm" {
			dev += ":" + d.Permissions
		}
		devices = append(devices, dev)
	}
	gpu, err := gpus(s)
	if err != nil {
		return nil, nil, wrong("%s", err)
	}
	if devices = append(devices, gpu...); len(devices) > 0 {
		k.set(list(devices), "devices")
	}
	if s.Privileged {
		k.set(true, "privileged")
	}

	nets, err := c.network(s, k, flag)
	if err != nil {
		return nil, nil, wrong("%s", err)
	}
	if after = append(nets, after...); len(after) > 0 {
		unit.set(list(after), "after")
		unit.set(list(after), "requires")
	}
	if err := health(s.HealthCheck, flag); err != nil {
		return nil, nil, wrong("%s", err)
	}
	if err := c.limits(s, flag); err != nil {
		return nil, nil, wrong("%s", err)
	}

	for _, n := range slices.Sorted(maps.Keys(s.Annotations)) {
		flag("annotation", n+"="+s.Annotations[n])
	}
	for _, d := range s.DNS {
		flag("dns", d)
	}
	for _, d := range s.DNSSearch {
		flag("dns-search", d)
	}
	for _, d := range s.DNSOpts {
		flag("dns-option", d)
	}
	for _, h := range slices.Sorted(maps.Keys(s.ExtraHosts)) {
		for _, ip := range s.ExtraHosts[h] {
			flag("add-host", h+":"+ip)
		}
	}
	for _, g := range s.GroupAdd {
		flag("group-add", g)
	}
	for _, o := range s.SecurityOpt {
		flag("security-opt", o)
	}
	for _, n := range slices.Sorted(maps.Keys(s.Sysctls)) {
		flag("sysctl", n+"="+s.Sysctls[n])
	}
	for _, n := range slices.Sorted(maps.Keys(s.Ulimits)) {
		u := s.Ulimits[n]
		if u.Single != 0 {
			flag("ulimit", n+"="+strconv.Itoa(u.Single))
		} else {
			flag("ulimit", fmt.Sprintf("%s=%d:%d", n, u.Soft, u.Hard))
		}
	}
	for f, v := range map[string]string{
		"ipc": s.Ipc, "pid": s.Pid, "uts": s.Uts, "userns": s.UserNSMode, "platform": s.Platform,
		"runtime": s.Runtime, "stop-signal": s.StopSignal, "mac-address": s.MacAddress,
	} {
		if v != "" {
			flag(f, v)
		}
	}
	if s.StopGracePeriod != nil {
		flag("stop-timeout", int(time.Duration(*s.StopGracePeriod).Seconds()))
	}
	if s.ShmSize != 0 {
		flag("shm-size", size(s.ShmSize))
	}
	if s.OomScoreAdj != 0 {
		flag("oom-score-adj", s.OomScoreAdj)
	}
	for f, on := range map[string]bool{
		// No stdin_open: a service's stdin is no terminal, and Docker will not attach it to
		// one with a TTY.
		"init": s.Init != nil && *s.Init, "read-only": s.ReadOnly, "tty": s.Tty,
		"oom-kill-disable": s.OomKillDisable,
	} {
		if on {
			flag(f, nil)
		}
	}
	if s.Scale != nil && *s.Scale > 1 {
		return nil, nil, wrong("`scale: %d` is not supported: write one service for each copy", *s.Scale)
	}
	if len(extra) > 0 {
		// The flags set from maps came in no order; one set twice, as an alias per network, once.
		slices.Sort(extra)
		extra = slices.Compact(extra)
		k.set(list(extra), "extraOptions")
	}

	switch policy, _, _ := strings.Cut(s.Restart, ":"); policy {
	case "", "on-failure":
		// oci-containers' own.
	case "no":
		c.lib = true
		unit.at("serviceConfig").set(expr(`lib.mkForce "no"`), "Restart")
	case "always", "unless-stopped":
		c.lib = true
		unit.at("serviceConfig").set(expr(`lib.mkForce "always"`), "Restart")
	default:
		return nil, nil, wrong("`restart: %s` is not supported: use `no`, `always`, `unless-stopped` or `on-failure`", s.Restart)
	}
	c.inGroup(unit)
	return k, unit, nil
}

// either gives a, or b when a is empty.
func either(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func port(p types.ServicePortConfig) string {
	s := strconv.Itoa(int(p.Target))
	ip := p.HostIP
	if strings.Contains(ip, ":") {
		ip = "[" + ip + "]"
	}
	switch {
	case p.Published != "" && ip != "":
		s = ip + ":" + p.Published + ":" + s
	case p.Published != "":
		s = p.Published + ":" + s
	case ip != "":
		s = ip + "::" + s
	}
	if p.Protocol != "" && p.Protocol != "tcp" {
		s += "/" + p.Protocol
	}
	return s
}

// mounts gives a service's volumes and tmpfs, its secrets and configs among them, and the
// services that create its volumes.
func (c *converter) mounts(s types.ServiceConfig) ([]string, *attrs, []string, error) {
	var volumes, after []string
	tmpfs := &attrs{}
	for _, t := range s.Tmpfs {
		path, opts, _ := strings.Cut(t, ":")
		tmpfs.set(list(strings.FieldsFunc(opts, func(r rune) bool { return r == ',' })), path)
	}
	for _, v := range s.Volumes {
		var opts []string
		if v.ReadOnly {
			opts = append(opts, "ro")
		}
		var src string
		switch v.Type {
		case types.VolumeTypeBind:
			src = v.Source
			if v.Bind != nil {
				if v.Bind.SELinux != "" {
					opts = append(opts, v.Bind.SELinux)
				}
				if v.Bind.Propagation != "" {
					opts = append(opts, v.Bind.Propagation)
				}
			}
		case types.VolumeTypeVolume:
			if v.Source != "" {
				vol, ok := c.p.Volumes[v.Source]
				if !ok {
					return nil, nil, nil, fmt.Errorf("the volume `%s` is not declared in `volumes`", v.Source)
				}
				src = vol.Name
				if !vol.External && (vol.Driver != "" || len(vol.DriverOpts) > 0 || len(vol.Labels) > 0) {
					c.volumes[vol.Name] = create(vol.Driver, vol.DriverOpts, vol.Labels, []string{vol.Name})
					after = append(after, c.backend+"-volume-"+vol.Name+".service")
				}
			}
			if v.Volume != nil {
				if v.Volume.Subpath != "" {
					return nil, nil, nil, fmt.Errorf("a volume's `subpath` is not supported: mount the whole volume, or a folder instead")
				}
				if v.Volume.NoCopy {
					opts = append(opts, "nocopy")
				}
			}
		case types.VolumeTypeTmpfs:
			var o []string
			if v.Tmpfs != nil && v.Tmpfs.Size != 0 {
				o = append(o, "size="+size(v.Tmpfs.Size))
			}
			if v.Tmpfs != nil && v.Tmpfs.Mode != 0 {
				o = append(o, fmt.Sprintf("mode=%o", v.Tmpfs.Mode))
			}
			tmpfs.set(list(o), v.Target)
			continue
		default:
			return nil, nil, nil, fmt.Errorf("a volume of type `%s` is not supported", v.Type)
		}
		m := v.Target
		if src != "" {
			m = src + ":" + m
		}
		if len(opts) > 0 {
			m += ":" + strings.Join(opts, ",")
		}
		volumes = append(volumes, m)
	}

	files := func(kind string, refs []types.FileReferenceConfig, objs map[string]types.FileObjectConfig, dir string) error {
		for _, r := range refs {
			obj, ok := objs[r.Source]
			if !ok {
				return fmt.Errorf("the %s `%s` is not declared in `%ss`", kind, r.Source, kind)
			}
			if obj.File == "" {
				return fmt.Errorf("the %s `%s` does not come from a file: set `file`, the only kind supported", kind, r.Source)
			}
			target := r.Target
			if target == "" {
				target = r.Source
			}
			if !strings.HasPrefix(target, "/") {
				target = dir + target
			}
			volumes = append(volumes, obj.File+":"+target+":ro")
		}
		return nil
	}
	secrets := map[string]types.FileObjectConfig{}
	for n, o := range c.p.Secrets {
		secrets[n] = types.FileObjectConfig(o)
	}
	configs := map[string]types.FileObjectConfig{}
	for n, o := range c.p.Configs {
		configs[n] = types.FileObjectConfig(o)
	}
	var srefs, crefs []types.FileReferenceConfig
	for _, r := range s.Secrets {
		srefs = append(srefs, types.FileReferenceConfig(r))
	}
	for _, r := range s.Configs {
		crefs = append(crefs, types.FileReferenceConfig(r))
	}
	if err := files("secret", srefs, secrets, "/run/secrets/"); err != nil {
		return nil, nil, nil, err
	}
	if err := files("config", crefs, configs, "/"); err != nil {
		return nil, nil, nil, err
	}
	return volumes, tmpfs, after, nil
}

// network attaches a container to its networks, or gives it its network mode.
// It gives the services that create its networks.
func (c *converter) network(s types.ServiceConfig, k *attrs, flag func(string, any)) ([]string, error) {
	if mode := s.NetworkMode; mode != "" {
		switch {
		case mode == "host" || mode == "none" || mode == "bridge":
			flag("network", mode)
		case strings.HasPrefix(mode, "service:"):
			flag("network", "container:"+c.names[strings.TrimPrefix(mode, "service:")])
		case strings.HasPrefix(mode, "container:"):
			flag("network", mode)
		default:
			return nil, fmt.Errorf("`network_mode: %s` is not supported", mode)
		}
		return nil, nil
	}
	names := slices.Sorted(maps.Keys(s.Networks))
	// Alone on Compose's default network, a container needs none of its own.
	if len(c.p.Services) == 1 && slices.Equal(names, []string{"default"}) && plain(c.p.Networks["default"]) {
		return nil, nil
	}
	var networks, after []string
	for _, n := range names {
		net, ok := c.p.Networks[n]
		if !ok {
			return nil, fmt.Errorf("the network `%s` is not declared in `networks`", n)
		}
		networks = append(networks, net.Name)
		if !net.External {
			var args []string
			if net.Internal {
				args = append(args, "--internal")
			}
			if net.EnableIPv6 != nil && *net.EnableIPv6 {
				args = append(args, "--ipv6")
			}
			for _, pool := range net.Ipam.Config {
				for f, v := range map[string]string{"subnet": pool.Subnet, "gateway": pool.Gateway, "ip-range": pool.IPRange} {
					if v != "" {
						args = append(args, "--"+f+"="+v)
					}
				}
			}
			slices.Sort(args)
			c.networks[net.Name] = create(net.Driver, net.DriverOpts, net.Labels, append(args, net.Name))
			after = append(after, c.backend+"-network-"+net.Name+".service")
		}
		cfg := s.Networks[n]
		if cfg == nil {
			cfg = &types.ServiceNetworkConfig{}
		}
		if cfg.UseServiceNameAlias == nil || *cfg.UseServiceNameAlias {
			flag("network-alias", s.Name)
		}
		for _, a := range append(slices.Clone(cfg.Aliases), c.aliases[s.Name]...) {
			flag("network-alias", a)
		}
		if cfg.Ipv4Address != "" {
			flag("ip", cfg.Ipv4Address)
		}
		if cfg.Ipv6Address != "" {
			flag("ip6", cfg.Ipv6Address)
		}
		if cfg.MacAddress != "" {
			flag("mac-address", cfg.MacAddress)
		}
	}
	k.set(list(networks), "networks")
	return after, nil
}

// plain says whether a network is Compose's default one as it comes.
func plain(n types.NetworkConfig) bool {
	return !bool(n.External) && !n.Internal && (n.Driver == "" || n.Driver == "bridge") &&
		len(n.DriverOpts) == 0 && len(n.Ipam.Config) == 0 && len(n.Labels) == 0 && n.EnableIPv6 == nil
}

// create gives the arguments that create a network or volume, its name last.
func create(driver string, opts map[string]string, labels map[string]string, rest []string) []string {
	var args []string
	if driver != "" {
		args = append(args, "--driver="+driver)
	}
	for _, n := range slices.Sorted(maps.Keys(opts)) {
		args = append(args, "--opt="+n+"="+opts[n])
	}
	for _, n := range slices.Sorted(maps.Keys(labels)) {
		args = append(args, "--label="+n+"="+labels[n])
	}
	return append(args, rest...)
}

func health(h *types.HealthCheckConfig, flag func(string, any)) error {
	if h == nil {
		return nil
	}
	if h.Disable || (len(h.Test) > 0 && h.Test[0] == "NONE") {
		flag("no-healthcheck", nil)
		return nil
	}
	if len(h.Test) > 0 {
		switch h.Test[0] {
		case "CMD":
			flag("health-cmd", shellJoin(h.Test[1:]))
		case "CMD-SHELL":
			flag("health-cmd", strings.Join(h.Test[1:], " "))
		default:
			return fmt.Errorf("a `healthcheck` test must start with `CMD`, `CMD-SHELL` or `NONE`")
		}
	}
	for f, d := range map[string]*types.Duration{
		"health-interval": h.Interval, "health-timeout": h.Timeout,
		"health-start-period": h.StartPeriod, "health-start-interval": h.StartInterval,
	} {
		if d != nil {
			flag(f, time.Duration(*d))
		}
	}
	if h.Retries != nil {
		flag("health-retries", *h.Retries)
	}
	return nil
}

// gpus gives the NVIDIA GPUs a service asks for, in `gpus` or `deploy.resources.reservations`, as
// CDI devices: Docker and Podman both take them, once the NVIDIA container toolkit is on.
func gpus(s types.ServiceConfig) ([]string, error) {
	requests := slices.Clone(s.Gpus)
	if s.Deploy != nil && s.Deploy.Resources.Reservations != nil {
		for _, r := range s.Deploy.Resources.Reservations.Devices {
			if !slices.Contains(r.Capabilities, "gpu") {
				return nil, fmt.Errorf("a device in `deploy.resources.reservations` without the `gpu` capability is not supported")
			}
			requests = append(requests, r)
		}
	}
	var out []string
	for _, r := range requests {
		if r.Driver != "" && r.Driver != "nvidia" {
			return nil, fmt.Errorf("a GPU with the driver `%s` is not supported: list its devices in `devices` instead", r.Driver)
		}
		switch {
		case len(r.IDs) > 0:
			for _, id := range r.IDs {
				out = append(out, "nvidia.com/gpu="+id)
			}
		case r.Count < 0:
			out = append(out, "nvidia.com/gpu=all")
		default:
			for i := range int(r.Count) {
				out = append(out, "nvidia.com/gpu="+strconv.Itoa(i))
			}
		}
	}
	return slices.Compact(out), nil
}

// limits gives a container's limits, from the service and from `deploy.resources`.
func (c *converter) limits(s types.ServiceConfig, flag func(string, any)) error {
	cpus, memory, pids := float64(s.CPUS), s.MemLimit, s.PidsLimit
	reserve := s.MemReservation
	if d := s.Deploy; d != nil {
		if d.Replicas != nil && *d.Replicas > 1 {
			return fmt.Errorf("`deploy.replicas: %d` is not supported: write one service for each copy", *d.Replicas)
		}
		if d.Mode != "" && d.Mode != "replicated" {
			return fmt.Errorf("`deploy.mode: %s` is not supported", d.Mode)
		}
		if l := d.Resources.Limits; l != nil {
			if l.NanoCPUs != 0 {
				cpus = float64(l.NanoCPUs)
			}
			if l.MemoryBytes != 0 {
				memory = l.MemoryBytes
			}
			if l.Pids != 0 {
				pids = l.Pids
			}
		}
		if r := d.Resources.Reservations; r != nil && r.MemoryBytes != 0 {
			reserve = r.MemoryBytes
		}
	}
	if cpus != 0 {
		flag("cpus", strconv.FormatFloat(cpus, 'f', -1, 32))
	}
	if memory != 0 {
		flag("memory", size(memory))
	}
	if reserve != 0 {
		flag("memory-reservation", size(reserve))
	}
	if s.MemSwapLimit != 0 {
		flag("memory-swap", size(s.MemSwapLimit))
	}
	if s.MemSwappiness != 0 {
		flag("memory-swappiness", int64(s.MemSwappiness))
	}
	if pids != 0 {
		flag("pids-limit", pids)
	}
	if s.CPUShares != 0 {
		flag("cpu-shares", s.CPUShares)
	}
	if s.CPUSet != "" {
		flag("cpuset-cpus", s.CPUSet)
	}
	return nil
}

// size writes bytes in the largest unit that holds them whole.
func size(b types.UnitBytes) string {
	for _, u := range []struct {
		suffix string
		bytes  int64
	}{{"g", 1 << 30}, {"m", 1 << 20}, {"k", 1 << 10}} {
		if int64(b)%u.bytes == 0 {
			return strconv.FormatInt(int64(b)/u.bytes, 10) + u.suffix
		}
	}
	return strconv.FormatInt(int64(b), 10)
}

// shellJoin writes arguments for a shell, each quoted when it needs to be.
func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a != "" && strings.Trim(a, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=,@%+") == "" {
			out[i] = a
		} else {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(out, " ")
}
