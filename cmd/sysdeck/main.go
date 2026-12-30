// Command sysdeck runs the web app.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zabriskije/sysdeck/internal/alerts"
	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/compose"
	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/images"
	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/meta"
	"github.com/zabriskije/sysdeck/internal/metrics"
	"github.com/zabriskije/sysdeck/internal/nixos"
	"github.com/zabriskije/sysdeck/internal/server"
	"github.com/zabriskije/sysdeck/internal/settings"
	"github.com/zabriskije/sysdeck/internal/systemd"
	"github.com/zabriskije/sysdeck/internal/ui"
)

const defaultListen = "127.0.0.1:9898"

// help leaves out the flags only the NixOS module sets: nobody types them.
const help = meta.Name + ` is configured in your NixOS flake.

Commands:
  sysdeck hash-password    Create a password hash for your flake
  sysdeck -demo            Try the app with sample data

Options:
  -listen     Address and port (default ` + defaultListen + `)
  -version    Show the version
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		if err := hashPassword(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// For the module, as it builds: not in the help.
	if len(os.Args) == 3 && os.Args[1] == "check-settings" {
		if err := checkSettings(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "services.sysdeck.settings:", err)
			os.Exit(1)
		}
		return
	}

	version := flag.Bool("version", false, "show the version")
	listen := flag.String("listen", defaultListen, "address and port")
	demo := flag.Bool("demo", false, "try the app with sample data")
	demoEngine := flag.String("demo-engine", "", "with -demo, simulate a Docker failure: stopped, denied or failed")
	units := flag.String("containers", "", "containers to manage: docker-caddy.service,...")
	needs := flag.String("needs", "", "containers each one depends on: docker-app.service=docker-db.service+docker-redis.service,...")
	imageList := flag.String("images", "", "image of each container: docker-caddy.service=caddy:2,...")
	rootless := flag.String("rootless", "", "containers a user's own Podman runs: podman-app.service=user=socket,...")
	built := flag.String("built", "", "containers whose image is built by Nix")
	logins := flag.String("logins", "", "private registry logins: ghcr.io=user=password-file,...")
	settingsFile := flag.String("settings", "", "file with the settings set in the configuration")
	groups := flag.String("groups", "", "groups of containers: their systemd targets")
	authMode := flag.String("auth", "password", "sign-in type: password, proxy or none")
	passwordFile := flag.String("password-file", "", "file with the password hash")
	passwordOption := flag.String("password-option", "passwordHashFile", "option of the module that sets the password")
	proxyHeader := flag.String("proxy-header", "Remote-User", "header with the user name")
	proxyUsers := flag.String("proxy-users", "", "users allowed in through the proxy (empty: all)")
	proxyLogout := flag.String("proxy-logout", "", "sign-out page of the proxy")
	trusted := flag.String("trusted-proxies", "127.0.0.1,::1", "addresses or networks of the proxies to trust")
	stacksDir := flag.String("stacks-dir", "", "folder of the containers' Nix files")
	files := flag.String("files", "", "JSON file that maps each container to its Nix file")
	flake := flag.String("flake", "", "folder of the flake")
	dataDir := flag.String("data-dir", "/srv", "folder for the data of converted Compose files")
	backend := flag.String("backend", "docker", "docker or podman")
	stateDir := flag.String("state-dir", "", "folder where the app saves its own data")
	pciIDs := flag.String("pci-ids", "", "file used to find the GPU name")
	flag.Usage = func() { _, _ = fmt.Fprint(flag.CommandLine.Output(), help) }
	flag.Parse()

	if *version {
		fmt.Println(meta.Name, meta.Version)
		return
	}

	proxies, err := server.ParseProxies(*trusted)
	if err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
	gate, err := loadGate(*authMode, *passwordFile, *stateDir)
	if err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
	if gate != nil && gate.Declared() {
		gate.Option = *passwordOption
	}
	list := func(s string) []string { return strings.FieldsFunc(s, func(r rune) bool { return r == ',' }) }
	var proxyAuth *server.ProxyAuth
	if *authMode == "proxy" {
		if len(proxies) == 0 || strings.TrimSpace(*proxyHeader) == "" {
			slog.Error(meta.Name + " stopped: -auth proxy needs -trusted-proxies and -proxy-header")
			os.Exit(1)
		}
		proxyAuth = &server.ProxyAuth{Header: strings.TrimSpace(*proxyHeader), Users: list(*proxyUsers), Logout: *proxyLogout}
	} else if *proxyUsers != "" || *proxyLogout != "" {
		slog.Error(meta.Name + " stopped: -proxy-users and -proxy-logout go with -auth proxy")
		os.Exit(1)
	}
	switch {
	case proxyAuth != nil:
		slog.Info("signing in via proxy", "header", proxyAuth.Header, "proxies", *trusted)
	case gate == nil:
		slog.Warn("authentication disabled: anyone who reaches " + *listen + " has full control of the containers")
	case gate.Code() != "":
		slog.Warn("no password set: open http://" + *listen + " and enter code " + gate.Code())
	}

	if (*stacksDir == "") != (*files == "") || (*stacksDir == "") != (*flake == "") {
		slog.Error(meta.Name + " stopped: -stacks-dir, -files and -flake go together")
		os.Exit(1)
	}
	if !slices.Contains([]string{"", "stopped", "denied", "failed"}, *demoEngine) || (*demoEngine != "" && !*demo) {
		slog.Error(meta.Name + " stopped: -demo-engine is stopped, denied or failed, and goes with -demo")
		os.Exit(1)
	}
	if *backend != "docker" && *backend != "podman" {
		slog.Error(meta.Name + " stopped: -backend is docker or podman")
		os.Exit(1)
	}
	if !filepath.IsAbs(*dataDir) {
		slog.Error(meta.Name + " stopped: -data-dir is an absolute path")
		os.Exit(1)
	}
	registryLogins, err := parseLogins(*logins)
	if err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
	rootlessUnits, err := parseRootless(*rootless)
	if err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
	cfg := config{
		listen: *listen, demo: *demo, demoEngine: *demoEngine,
		units: list(*units), groups: list(*groups), needs: parseNeeds(*needs),
		images: parseImages(*imageList), rootless: rootlessUnits, built: list(*built), logins: registryLogins, settings: *settingsFile,
		flake: *flake, stacksDir: *stacksDir, files: *files, stateDir: *stateDir,
		compose: compose.Options{DataDir: *dataDir, Backend: *backend},
		pciIDs:  *pciIDs,
	}
	if err := run(cfg, gate, proxies, proxyAuth); err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
}

// pace reads often only for who is looking; the charts show an hour.
var pace = metrics.Pace{Live: 2 * time.Second, Idle: time.Minute, Keep: 5 * time.Second, Span: time.Hour}

// checkEvery is how often the images are checked for updates.
const checkEvery = 6 * time.Hour

// config is what the flags say.
type config struct {
	listen, demoEngine      string
	demo                    bool
	units, groups           []string
	needs                   map[string][]string
	images                  map[string]string
	rootless                []containers.Rootless
	built                   []string
	logins                  []containers.Login
	settings                string
	flake, stacksDir, files string
	pciIDs                  string
	stateDir                string
	compose                 compose.Options
}

// parseImages reads -images: unit=image, comma separated.
func parseImages(s string) map[string]string {
	images := map[string]string{}
	for entry := range strings.SplitSeq(s, ",") {
		unit, image, ok := strings.Cut(entry, "=")
		if ok && unit != "" && image != "" {
			images[unit] = image
		}
	}
	return images
}

// parseRootless reads -rootless: unit=user=socket, comma separated.
func parseRootless(s string) ([]containers.Rootless, error) {
	var out []containers.Rootless
	for entry := range strings.SplitSeq(s, ",") {
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "=", 3)
		if len(parts) != 3 || slices.Contains(parts, "") {
			return nil, fmt.Errorf("-rootless: %q is not unit=user=socket", entry)
		}
		out = append(out, containers.Rootless{Unit: parts[0], User: parts[1], Socket: parts[2]})
	}
	return out, nil
}

// parseLogins reads -logins: registry=user=file, comma separated, each password read from its file.
func parseLogins(s string) ([]containers.Login, error) {
	var logins []containers.Login
	for entry := range strings.SplitSeq(s, ",") {
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "=", 3)
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			return nil, fmt.Errorf("-logins: %q is not registry=user=file", entry)
		}
		password, err := os.ReadFile(parts[2])
		if err != nil {
			return nil, fmt.Errorf("-logins: the password for %s: %w", parts[0], err)
		}
		logins = append(logins, containers.Login{Server: parts[0], Username: parts[1], Password: strings.TrimSpace(string(password))})
	}
	return logins, nil
}

// parseNeeds reads -needs: unit=needed+needed, comma separated.
func parseNeeds(s string) map[string][]string {
	needs := map[string][]string{}
	for entry := range strings.SplitSeq(s, ",") {
		unit, needed, ok := strings.Cut(entry, "=")
		if ok && unit != "" && needed != "" {
			needs[unit] = strings.Split(needed, "+")
		}
	}
	return needs
}

// checkSettings says what is wrong in the settings the configuration sets. Its file is made by Nix, so
// the line would lead nowhere.
func checkSettings(file string) error {
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if p := settings.Check(text); p != nil {
		return errors.New(p.Text)
	}
	return nil
}

// openSettings opens the settings' file: the configuration's, when it sets them, else the one in the
// containers' folder or, without one, in the state folder. Without a state folder, where the secrets
// go, all is kept in memory.
func openSettings(ctx context.Context, cfg config, units systemd.Manager, folder string) (*settings.Store, error) {
	o := settings.Options{Track: nixos.GitCLI{}.Track, Units: cfg.units, Groups: cfg.groups}
	if cfg.demo {
		list, err := units.Units(ctx)
		if err != nil {
			return nil, err
		}
		o.Units, o.Groups = nil, systemd.DemoGroups()
		for _, u := range list {
			if !strings.HasSuffix(u.Name, ".target") {
				o.Units = append(o.Units, u.Name)
			}
		}
	}
	if cfg.stateDir != "" {
		// A secret's path is written in the file: whole, wherever the app starts.
		state, err := filepath.Abs(cfg.stateDir)
		if err != nil {
			return nil, err
		}
		o.File, o.Secrets = filepath.Join(cmp.Or(folder, state), settings.FileName), filepath.Join(state, "secrets")
	}
	if cfg.settings != "" {
		if _, err := os.Stat(o.File); o.File != "" && err == nil {
			slog.Warn("ignoring settings.yaml: the configuration sets the settings", "file", o.File)
		}
		o.File, o.Managed = cfg.settings, true
	}
	return settings.Open(ctx, o), nil
}

// listenOn listens on addr. Go would take 0.0.0.0 as every address, IPv6 too.
func listenOn(ctx context.Context, addr string) (net.Listener, error) {
	network := "tcp"
	if host, _, err := net.SplitHostPort(addr); err == nil && net.ParseIP(host).To4() != nil {
		network = "tcp4"
	}
	return (&net.ListenConfig{}).Listen(ctx, network, addr)
}

func run(cfg config, gate *auth.Gate, proxies server.Proxies, proxyAuth *server.ProxyAuth) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var units systemd.Manager
	var stats *metrics.Recorder
	var logs journal.Reader = journal.Journalctl{}
	var nix server.Nix
	// folder is the containers' folder on disk; empty: none.
	var folder string
	var runner images.Runner
	// restarts is nil in the demo, where nothing restarts by itself.
	var restarts alerts.RestartCounter
	if cfg.demo {
		n := nixos.NewDemo()
		nix = server.Nix{Files: n, Folder: n, Check: n, Rebuild: n, Compose: cfg.compose}
		units = systemd.NewDemo(ctx, time.Second)
		logs = journal.NewDemo(units)
		d := metrics.NewDemo(units)
		d.Silence(cfg.demoEngine)
		stats = metrics.NewRecorder(ctx, d, pace, d.Past(ctx, pace.Span, pace.Keep))
		runner = images.NewDemo(ctx, units, 1500*time.Millisecond)
	} else {
		if len(cfg.units) == 0 {
			slog.Warn("no containers given: set -containers, or enable the NixOS module")
		}
		bus, err := systemd.Connect(ctx, cfg.units, cfg.groups, cfg.needs)
		if err != nil {
			return fmt.Errorf("%w (no systemd here? run with -demo)", err)
		}
		defer func() { _ = bus.Close() }()
		units, restarts = bus, bus
		if cfg.stacksDir != "" {
			dir, err := nixos.NewFiles(nixos.SourceRoot(ctx, cfg.flake), cfg.stacksDir, cfg.files, nixos.GitCLI{})
			if err != nil {
				return err
			}
			folder = dir.Path()
			nix = server.Nix{Files: dir, Folder: dir, Check: nixos.Parser{}, Rebuild: nixos.NewRebuild(bus), Compose: cfg.compose}
		}
		var listers containers.Engines
		byID, owners := map[string]images.Engine{}, map[string]string{}
		for _, e := range containers.System(cfg.units, cfg.rootless) {
			id := containers.EngineID(e.Kind, e.User)
			listers, byID[id] = append(listers, e), e
			if e.User != "" {
				for _, u := range e.Units {
					owners[u] = id
				}
			}
		}
		src := metrics.NewLinux(os.DirFS("/"), cfg.pciIDs, units, listers)
		var past []metrics.Point
		if cfg.stateDir != "" {
			past = metrics.Restore(cfg.stateDir, pace.Span)
		}
		stats = metrics.NewRecorder(ctx, src, pace, past)
		if cfg.stateDir != "" {
			defer func() {
				if err := stats.Save(cfg.stateDir); err != nil {
					slog.Warn("could not keep the last hour's numbers", "error", err)
				}
			}()
		}
		runner = images.New(ctx, byID, images.NewDistribution(), bus, cfg.images, owners, cfg.built, cfg.logins, checkEvery)
	}
	st, err := openSettings(ctx, cfg, units, folder)
	if err != nil {
		return err
	}
	if gate != nil {
		gate.TimeoutOf = st.SessionTimeout
	}
	imgs := images.NewAuto(ctx, runner, st)

	al := alerts.New(st, alerts.Shoutrrr{})
	if cfg.demo {
		if al, err = alerts.NewDemo(st, st.First()); err != nil {
			return err
		}
	}
	sources := alerts.Sources{Stats: stats, Updates: imgs, Restarts: restarts}
	// A nil gate in the interface would not read as none.
	if gate != nil {
		sources.SignIns = gate
	}
	go alerts.Watch(ctx, al, sources)

	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           server.New(ui.Files(), units, stats, logs, gate, proxies, proxyAuth, nix, imgs, al, st),
		ReadHeaderTimeout: 10 * time.Second,
		// Requests end with the app, so the live streams close and Shutdown need not wait them out.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	l, err := listenOn(ctx, cfg.listen)
	if err != nil {
		return err
	}
	failed := make(chan error, 1)
	go func() {
		slog.Info(meta.Name + " running at http://" + cfg.listen)
		if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
