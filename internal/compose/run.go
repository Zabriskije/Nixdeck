package compose

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// runLine is a line that starts a `docker run`, as pasted from a guide.
var runLine = regexp.MustCompile(`(?m)^[ \t]*(?:\$[ \t]+)?(?:sudo[ \t]+)?(?:docker|podman)[ \t]+(?:container[ \t]+)?(?:run|create)\b`)

// fromRun turns a text of `docker run` commands into a Compose file, one service each;
// ok is false when the text has none, or is a Compose file already.
func fromRun(text string) (compose string, ok bool, err error) {
	if !runLine.MatchString(text) || topServices.MatchString(text) {
		return "", false, nil
	}
	commands, err := words(text)
	if err != nil {
		return "", true, err
	}
	r := runs{services: map[string]any{}, networks: map[string]any{}, volumes: map[string]any{}, made: map[string]bool{}}
	var not []string
	for _, cmd := range commands {
		n, err := r.command(cmd)
		if err != nil {
			return "", true, err
		}
		not = append(not, n...)
	}
	if len(not) > 0 {
		them := "them"
		if len(not) == 1 {
			them = "it"
		}
		return "", true, errors.New("not supported: " + strings.Join(not, ", ") + ". Remove " + them + ", then add by hand what the Nix file still needs")
	}
	if len(r.services) == 0 {
		return "", true, errors.New("the text has no `docker run` to convert")
	}
	r.resolve()
	file := map[string]any{"services": r.services}
	if len(r.networks) > 0 {
		file["networks"] = r.networks
	}
	if len(r.volumes) > 0 {
		file["volumes"] = r.volumes
	}
	// JSON is YAML too.
	b, err := json.Marshal(file)
	return string(b), true, err
}

var topServices = regexp.MustCompile(`(?m)^services[ \t]*:`)

// words splits a shell text into its commands' words, as the shell would without running
// anything: quotes, escapes, lines joined by a backslash, comments, and `;` or `&&` between
// commands. A `$` meant literally (in single quotes, or escaped) is written `$$`, as Compose
// reads it; the working folder (`$(pwd)`, `$PWD`) is the project's, `.`.
func words(text string) ([][]string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var (
		commands [][]string
		cmd      []string
		w        strings.Builder
		in       bool
	)
	word := func() {
		if in {
			cmd = append(cmd, w.String())
			w.Reset()
			in = false
		}
	}
	end := func() {
		word()
		if len(cmd) > 0 {
			commands = append(commands, cmd)
			cmd = nil
		}
	}
	literal := func(c byte) {
		if c == '$' {
			w.WriteString("$$")
		} else {
			w.WriteByte(c)
		}
	}
	// dollar reads a `$` at i, and says how many bytes it took.
	dollar := func(i int) (int, error) {
		rest := text[i:]
		for _, pwd := range []string{"$(pwd)", "${PWD}"} {
			if strings.HasPrefix(rest, pwd) {
				w.WriteByte('.')
				return len(pwd), nil
			}
		}
		if strings.HasPrefix(rest, "$PWD") && (len(rest) == 4 || !nameByte(rest[4])) {
			w.WriteByte('.')
			return 4, nil
		}
		if strings.HasPrefix(rest, "$(") {
			return 0, errors.New("`$(…)` runs a command, which the conversion cannot: write its result in")
		}
		w.WriteByte('$')
		return 1, nil
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == ' ' || c == '\t':
			word()
		case c == '\n' || c == ';':
			end()
		case c == '&' && i+1 < len(text) && text[i+1] == '&':
			end()
			i++
		case c == '|' || c == '&' || c == '>' || c == '<' || c == '`':
			return nil, fmt.Errorf("`%c` is not supported: give only the `docker run` commands", c)
		case c == '#' && !in:
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
		case c == '\\':
			if i+1 < len(text) {
				i++
				if text[i] != '\n' {
					in = true
					literal(text[i])
				}
			}
		case c == '\'':
			in = true
			j := strings.IndexByte(text[i+1:], '\'')
			if j < 0 {
				return nil, errors.New("a `'` is not closed")
			}
			for k := i + 1; k <= i+j; k++ {
				literal(text[k])
			}
			i += j + 1
		case c == '"':
			in = true
			closed := false
			for i++; i < len(text); i++ {
				c := text[i]
				if c == '"' {
					closed = true
					break
				}
				switch {
				case c == '\\' && i+1 < len(text) && strings.IndexByte("$`\"\\\n", text[i+1]) >= 0:
					i++
					if text[i] != '\n' {
						literal(text[i])
					}
				case c == '$':
					n, err := dollar(i)
					if err != nil {
						return nil, err
					}
					i += n - 1
				case c == '`':
					return nil, errors.New("`` `…` `` runs a command, which the conversion cannot: write its result in")
				default:
					w.WriteByte(c)
				}
			}
			if !closed {
				return nil, errors.New("a `\"` is not closed")
			}
		case c == '$':
			in = true
			n, err := dollar(i)
			if err != nil {
				return nil, err
			}
			i += n - 1
		default:
			in = true
			w.WriteByte(c)
		}
	}
	end()
	return commands, nil
}

func nameByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

type runs struct {
	services map[string]any
	networks map[string]any
	volumes  map[string]any
	// made names the networks and volumes the text creates itself.
	made map[string]bool
	// containers maps each `--name` to its service, for `--network container:<name>`.
	containers map[string]string
	order      []string
}

// command reads one command; not lists its options the conversion does not know.
func (r *runs) command(args []string) (not []string, err error) {
	if len(args) > 0 && args[0] == "$" {
		args = args[1:]
	}
	if len(args) > 0 && args[0] == "sudo" {
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "docker" && args[0] != "podman" {
		return nil, fmt.Errorf("only `docker run` commands can be converted: remove `%s`", strings.Join(args, " "))
	}
	tool, args := args[0], args[1:]
	if len(args) > 0 && args[0] == "container" {
		args = args[1:]
	}
	full := tool + " " + strings.Join(args, " ")
	switch {
	case len(args) > 0 && (args[0] == "run" || args[0] == "create"):
		return r.run(args[1:])
	case len(args) == 2 && args[0] == "pull":
		// The image is pulled when its container starts.
		return nil, nil
	case len(args) == 3 && args[1] == "create" && (args[0] == "network" || args[0] == "volume"):
		into := r.networks
		if args[0] == "volume" {
			into = r.volumes
		}
		into[args[2]] = map[string]any{"name": args[2]}
		r.made[args[0]+" "+args[2]] = true
		return nil, nil
	}
	return nil, fmt.Errorf("only `docker run` commands can be converted: remove `%s`", full)
}

// option is what one of `docker run`'s options sets in the service.
type option struct {
	// value is false for a switch.
	value bool
	set   func(r *runs, s map[string]any, v string) error
}

func field(key string) option {
	return option{true, func(_ *runs, s map[string]any, v string) error { s[key] = v; return nil }}
}

func number(key string) option {
	return option{true, func(_ *runs, s map[string]any, v string) error {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fmt.Errorf("`%s` is not a number", v)
		}
		s[key] = n
		return nil
	}}
}

func each(key string) option {
	return option{true, func(_ *runs, s map[string]any, v string) error {
		l, _ := s[key].([]any)
		s[key] = append(l, v)
		return nil
	}}
}

func on(key string) option {
	return option{false, func(_ *runs, s map[string]any, v string) error {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("`%s` is neither true nor false", v)
		}
		s[key] = b
		return nil
	}}
}

// The person typing's terminal and the command's own lifetime: a service has neither.
var ignore = option{false, func(*runs, map[string]any, string) error { return nil }}

var options = map[string]option{
	"detach": ignore, "interactive": ignore, "tty": ignore, "rm": ignore, "quiet": ignore,
	"sig-proxy": ignore,

	"name":               field("container_name"),
	"hostname":           field("hostname"),
	"domainname":         field("domainname"),
	"user":               field("user"),
	"workdir":            field("working_dir"),
	"restart":            field("restart"),
	"memory":             field("mem_limit"),
	"memory-reservation": field("mem_reservation"),
	"memory-swap":        field("memswap_limit"),
	"memory-swappiness":  number("mem_swappiness"),
	"cpus":               field("cpus"),
	"cpu-shares":         number("cpu_shares"),
	"cpuset-cpus":        field("cpuset"),
	"pids-limit":         number("pids_limit"),
	"shm-size":           field("shm_size"),
	"stop-signal":        field("stop_signal"),
	"pull":               field("pull_policy"),
	"platform":           field("platform"),
	"ipc":                field("ipc"),
	"pid":                field("pid"),
	"userns":             field("userns_mode"),
	"uts":                field("uts"),
	"runtime":            field("runtime"),
	"mac-address":        field("mac_address"),
	"oom-score-adj":      number("oom_score_adj"),

	"publish":      each("ports"),
	"volume":       each("volumes"),
	"tmpfs":        each("tmpfs"),
	"env":          each("environment"),
	"env-file":     each("env_file"),
	"label":        each("labels"),
	"add-host":     each("extra_hosts"),
	"dns":          each("dns"),
	"dns-search":   each("dns_search"),
	"dns-option":   each("dns_opt"),
	"device":       each("devices"),
	"cap-add":      each("cap_add"),
	"cap-drop":     each("cap_drop"),
	"group-add":    each("group_add"),
	"security-opt": each("security_opt"),
	"sysctl":       each("sysctls"),
	"expose":       each("expose"),
	"link":         each("links"),
	"volumes-from": each("volumes_from"),
	"annotation":   each("annotations"),

	"privileged":       on("privileged"),
	"read-only":        on("read_only"),
	"init":             on("init"),
	"oom-kill-disable": on("oom_kill_disable"),

	"entrypoint": {true, func(_ *runs, s map[string]any, v string) error {
		s["entrypoint"] = []any{v}
		return nil
	}},
	"stop-timeout": {true, func(_ *runs, s map[string]any, v string) error {
		if _, err := strconv.Atoi(v); err != nil {
			return fmt.Errorf("`%s` is not a number of seconds", v)
		}
		s["stop_grace_period"] = v + "s"
		return nil
	}},
	"network":       {true, (*runs).network},
	"network-alias": {true, (*runs).alias},
	"mount":         {true, (*runs).mount},
	"gpus":          {true, (*runs).gpus},
	"ulimit": {true, func(_ *runs, s map[string]any, v string) error {
		name, limits, ok := strings.Cut(v, "=")
		soft, hard, both := strings.Cut(limits, ":")
		if !ok {
			return fmt.Errorf("`--ulimit %s` needs a value, `name=soft:hard`", v)
		}
		m, _ := s["ulimits"].(map[string]any)
		if m == nil {
			m = map[string]any{}
			s["ulimits"] = m
		}
		if both {
			m[name] = map[string]any{"soft": soft, "hard": hard}
		} else {
			m[name] = soft
		}
		return nil
	}},
	"log-driver": {true, func(_ *runs, s map[string]any, v string) error {
		loggingOf(s)["driver"] = v
		return nil
	}},
	"log-opt": {true, func(_ *runs, s map[string]any, v string) error {
		k, val, _ := strings.Cut(v, "=")
		l := loggingOf(s)
		opts, _ := l["options"].(map[string]any)
		if opts == nil {
			opts = map[string]any{}
			l["options"] = opts
		}
		opts[k] = val
		return nil
	}},
	"health-cmd": {true, func(_ *runs, s map[string]any, v string) error {
		healthOf(s)["test"] = []any{"CMD-SHELL", v}
		return nil
	}},
	"health-interval":       healthField("interval"),
	"health-timeout":        healthField("timeout"),
	"health-start-period":   healthField("start_period"),
	"health-start-interval": healthField("start_interval"),
	"health-retries": {true, func(_ *runs, s map[string]any, v string) error {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("`%s` is not a number", v)
		}
		healthOf(s)["retries"] = n
		return nil
	}},
	"no-healthcheck": {false, func(_ *runs, s map[string]any, v string) error {
		if v == "true" {
			healthOf(s)["disable"] = true
		}
		return nil
	}},
}

var shorts = map[byte]string{
	'd': "detach", 'i': "interactive", 't': "tty", 'q': "quiet", 'h': "hostname", 'u': "user",
	'w': "workdir", 'm': "memory", 'c': "cpu-shares", 'p': "publish", 'v': "volume",
	'e': "env", 'l': "label",
}

var aliases = map[string]string{"net": "network", "net-alias": "network-alias", "dns-opt": "dns-option"}

func loggingOf(s map[string]any) map[string]any {
	l, _ := s["logging"].(map[string]any)
	if l == nil {
		l = map[string]any{}
		s["logging"] = l
	}
	return l
}

func healthOf(s map[string]any) map[string]any {
	h, _ := s["healthcheck"].(map[string]any)
	if h == nil {
		h = map[string]any{}
		s["healthcheck"] = h
	}
	return h
}

func healthField(key string) option {
	return option{true, func(_ *runs, s map[string]any, v string) error {
		healthOf(s)[key] = v
		return nil
	}}
}

// run reads a `docker run`'s options, its image and its command.
func (r *runs) run(args []string) (not []string, err error) {
	s := map[string]any{}
	i := 0
	next := func() (string, bool) {
		if i+1 >= len(args) {
			return "", false
		}
		i++
		return args[i], true
	}
	apply := func(name, flag string, value *string) error {
		if a, ok := aliases[name]; ok {
			name = a
		}
		o, ok := options[name]
		if !ok {
			not = append(not, "`"+flag+"`")
			if value == nil && strings.HasPrefix(flag, "--") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				// What follows is its value or the image, which cannot be told apart: stop here.
				return errStop
			}
			return nil
		}
		v := "true"
		switch {
		case value != nil:
			v = *value
		case o.value:
			var got bool
			if v, got = next(); !got {
				return fmt.Errorf("`%s` needs a value", flag)
			}
		}
		if err := o.set(r, s, v); err != nil {
			return fmt.Errorf("`%s`: %w", flag, err)
		}
		return nil
	}
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			break
		}
		if strings.HasPrefix(a, "--") {
			name, value, has := strings.Cut(a[2:], "=")
			var vp *string
			if has {
				vp = &value
			}
			if err := apply(name, "--"+name, vp); err != nil {
				if errors.Is(err, errStop) {
					return not, nil
				}
				return nil, err
			}
			continue
		}
		// A cluster of short options, the last of which may take the rest as its value.
		for j := 1; j < len(a); j++ {
			name, ok := shorts[a[j]]
			if !ok {
				not = append(not, "`-"+string(a[j])+"`")
				continue
			}
			var vp *string
			if options[name].value && j+1 < len(a) {
				rest := strings.TrimPrefix(a[j+1:], "=")
				vp = &rest
			}
			if err := apply(name, "-"+string(a[j]), vp); err != nil {
				return nil, err
			}
			if vp != nil {
				break
			}
		}
	}
	if i >= len(args) {
		return nil, errors.New("a `docker run` without an image: give it after the options")
	}
	image := args[i]
	s["image"] = image
	if cmd := args[i+1:]; len(cmd) > 0 {
		l := make([]any, len(cmd))
		for k, c := range cmd {
			l[k] = c
		}
		s["command"] = l
	}
	name := image
	if n, ok := s["container_name"].(string); ok {
		name = n
	} else {
		name = name[strings.LastIndexByte(name, '/')+1:]
		name, _, _ = strings.Cut(name, "@")
		name, _, _ = strings.Cut(name, ":")
	}
	key := serviceName(name)
	for n := 2; r.services[key] != nil; n++ {
		key = serviceName(name) + "-" + strconv.Itoa(n)
	}
	r.services[key] = s
	r.order = append(r.order, key)
	if n, ok := s["container_name"].(string); ok {
		if r.containers == nil {
			r.containers = map[string]string{}
		}
		r.containers[n] = key
	}
	return not, nil
}

var errStop = errors.New("stop")

func serviceName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; nameByte(c) || c == '-' || c == '.' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}

func (r *runs) network(s map[string]any, v string) error {
	switch {
	case v == "bridge" || v == "default":
		// Compose's own network, which also lets the services find each other by name.
	case v == "host" || v == "none" || strings.HasPrefix(v, "container:"):
		s["network_mode"] = v
	default:
		attach(s, v)
		if r.networks[v] == nil {
			// `docker run` needs it to be there already.
			r.networks[v] = map[string]any{"name": v, "external": true}
		}
	}
	return nil
}

// attach puts the service on a network and gives back its settings there.
func attach(s map[string]any, n string) map[string]any {
	nets, _ := s["networks"].(map[string]any)
	if nets == nil {
		nets = map[string]any{}
		s["networks"] = nets
	}
	cfg, _ := nets[n].(map[string]any)
	if cfg == nil {
		cfg = map[string]any{}
		nets[n] = cfg
	}
	return cfg
}

// alias waits for the networks: an alias is on each the service joins, given before or after.
func (r *runs) alias(s map[string]any, v string) error {
	l, _ := s["x-aliases"].([]any)
	s["x-aliases"] = append(l, v)
	return nil
}

func (r *runs) mount(s map[string]any, v string) error {
	m := map[string]any{"type": "volume"}
	for _, kv := range strings.Split(v, ",") {
		k, val, has := strings.Cut(kv, "=")
		switch k {
		case "type":
			m["type"] = val
		case "source", "src":
			m["source"] = val
		case "target", "destination", "dst":
			m["target"] = val
		case "readonly", "ro":
			if !has || val == "true" || val == "1" {
				m["read_only"] = true
			}
		case "bind-propagation":
			m["bind"] = map[string]any{"propagation": val}
		case "volume-nocopy":
			m["volume"] = map[string]any{"nocopy": !has || val == "true" || val == "1"}
		case "tmpfs-size":
			m["tmpfs"] = map[string]any{"size": val}
		default:
			return fmt.Errorf("`%s` is not supported", k)
		}
	}
	l, _ := s["volumes"].([]any)
	s["volumes"] = append(l, m)
	return nil
}

func (r *runs) gpus(s map[string]any, v string) error {
	v = strings.Trim(v, `"`)
	if v == "all" {
		s["gpus"] = "all"
		return nil
	}
	req := map[string]any{"driver": "nvidia"}
	for _, kv := range strings.Split(v, ",") {
		k, val, has := strings.Cut(kv, "=")
		switch {
		case !has:
			if ids, ok := req["device_ids"].([]any); ok {
				// `device=0,1`: the comma also parts the IDs.
				req["device_ids"] = append(ids, k)
				continue
			}
			n, err := strconv.Atoi(k)
			if err != nil {
				return fmt.Errorf("`%s` is not supported: use `all`, a count or `device=<ids>`", v)
			}
			req["count"] = n
		case k == "count":
			if val == "all" {
				s["gpus"] = "all"
				return nil
			}
			n, err := strconv.Atoi(val)
			if err != nil {
				return fmt.Errorf("`%s` is not a count", val)
			}
			req["count"] = n
		case k == "device":
			req["device_ids"] = []any{val}
		case k == "driver":
			req["driver"] = val
		default:
			return fmt.Errorf("`%s` is not supported: use `all`, a count or `device=<ids>`", k)
		}
	}
	l, _ := s["gpus"].([]any)
	s["gpus"] = append(l, req)
	return nil
}

// resolve settles what depends on the other commands: a network or volume they create,
// a container they name, and the aliases.
func (r *runs) resolve() {
	for _, key := range r.order {
		s := r.services[key].(map[string]any)
		if mode, ok := s["network_mode"].(string); ok {
			if other, ok := r.containers[strings.TrimPrefix(mode, "container:")]; ok && strings.HasPrefix(mode, "container:") {
				s["network_mode"] = "service:" + other
			}
		}
		if l, ok := s["volumes"].([]any); ok {
			for _, v := range l {
				src, _, _ := strings.Cut(fmt.Sprint(v), ":")
				if m, ok := v.(map[string]any); ok {
					src, _ = m["source"].(string)
					if m["type"] != "volume" {
						continue
					}
				}
				if src == "" || strings.ContainsAny(src[:1], "./~$") {
					continue
				}
				// A named volume: `docker run` makes it when missing, and so does the Nix file.
				if r.volumes[src] == nil {
					r.volumes[src] = map[string]any{"name": src}
				}
			}
		}
		if l, ok := s["x-aliases"].([]any); ok {
			delete(s, "x-aliases")
			nets, _ := s["networks"].(map[string]any)
			if len(nets) == 0 {
				attach(s, "default")
				nets = s["networks"].(map[string]any)
			}
			for _, cfg := range nets {
				cfg.(map[string]any)["aliases"] = l
			}
		}
	}
	for n, v := range r.networks {
		if r.made["network "+n] {
			v.(map[string]any)["external"] = false
		}
	}
}
