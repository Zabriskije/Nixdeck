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

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		if err := hashPassword(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	listen := flag.String("listen", "127.0.0.1:9898", "address to listen on")
	demo := flag.Bool("demo", false, "show made-up containers instead of the system's (no systemd needed)")
	demoEngine := flag.String("demo-engine", "", "with -demo, Docker does not answer: stopped, denied or failed (for tests)")
	units := flag.String("containers", "", "the containers' services, comma separated (docker-caddy.service,...); the NixOS module sets it")
	needs := flag.String("needs", "", "what each container's service needs, comma separated (docker-app.service=docker-db.service+docker-redis.service,...); the NixOS module sets it")
	imageList := flag.String("images", "", "each container's image, comma separated (docker-caddy.service=caddy:2,...), kept by a prune and checked for updates; the NixOS module sets it")
	built := flag.String("built", "", "the containers whose image Nix builds, comma separated, which a rebuild updates, not a pull; the NixOS module sets it")
	logins := flag.String("logins", "", "the registries' logins, comma separated (ghcr.io=user=file,...), the file holding the password or token; the NixOS module sets it")
	alertChannels := flag.String("alert-channels", "", "the channels alerts go to that the configuration declares, comma separated (phone=file,...), the file holding the Shoutrrr URL; the NixOS module sets it")
	groups := flag.String("groups", "", "the groups' targets, comma separated, which the app may start, stop and restart; the NixOS module sets it")
	authMode := flag.String("auth", "password", "`password` to sign in with one, proxy through the one in front (-proxy-header), or none: anyone who reaches the app has full control of the containers")
	passwordFile := flag.String("password-file", "", "`file` with the password's hash, as hash-password prints it; empty: chosen in the browser")
	proxyHeader := flag.String("proxy-header", "Remote-User", "with -auth proxy, the `header` the proxy names the signed-in user in, believed only from -trusted-proxies")
	proxyUsers := flag.String("proxy-users", "", "with -auth proxy, the users let in, comma separated; empty: anyone the proxy lets through")
	proxyLogout := flag.String("proxy-logout", "", "with -auth proxy, the `URL` of the proxy's page to sign out")
	trusted := flag.String("trusted-proxies", "127.0.0.1,::1", "the proxies in front, comma separated addresses and networks (172.17.0.0/16): only from them is X-Forwarded-For believed")
	stacksDir := flag.String("stacks-dir", "", "`folder` of the containers' Nix files the app may edit and apply, from where the flake's copy in the store starts; empty: none (the NixOS module sets it)")
	files := flag.String("files", "", "`file` naming each editable container's Nix file, a JSON object from service to file; the NixOS module writes it")
	flake := flag.String("flake", "", "`folder` of the flake the system is built from, which -stacks-dir and -files are in")
	dataDir := flag.String("data-dir", "/srv", "`folder` a Compose file converted in the editor puts its data in: its relative paths start from <folder>/<project>; the NixOS module sets it")
	backend := flag.String("backend", "docker", "the containers' engine, docker or podman, as virtualisation.oci-containers.backend; the NixOS module sets it")
	stateDir := flag.String("state-dir", "", "`folder` the app keeps its data in, so sign-ins, a password chosen in the browser and the last hour's numbers outlive a restart")
	pciIDs := flag.String("pci-ids", "", "`file` of the PCI names, to name the GPU; empty: looked for in the usual places (the NixOS module sets it)")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		_, _ = fmt.Fprintf(out, "Usage:\n  %[1]s [flags]\n  %[1]s hash-password    print the hash of a password, for -password-file\n\nFlags:\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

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
	declared, err := parseAlertChannels(*alertChannels)
	if err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
	cfg := config{
		listen: *listen, demo: *demo, demoEngine: *demoEngine,
		units: list(*units), groups: list(*groups), needs: parseNeeds(*needs),
		images: parseImages(*imageList), built: list(*built), logins: registryLogins, alerts: declared,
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
	built                   []string
	logins                  []containers.Login
	alerts                  []alerts.Declared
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

// parseAlertChannels reads -alert-channels: name=file, comma separated, each URL read from its
// file and checked.
func parseAlertChannels(s string) ([]alerts.Declared, error) {
	var declared []alerts.Declared
	for entry := range strings.SplitSeq(s, ",") {
		if entry == "" {
			continue
		}
		name, file, ok := strings.Cut(entry, "=")
		if !ok || name == "" || file == "" {
			return nil, fmt.Errorf("-alert-channels: %q is not name=file", entry)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("-alert-channels: the URL of %s: %w", name, err)
		}
		url := strings.TrimSpace(string(b))
		if err := alerts.Check(url); err != nil {
			return nil, fmt.Errorf("-alert-channels: the URL of %s: %w", name, err)
		}
		declared = append(declared, alerts.Declared{Name: name, URL: url})
	}
	return declared, nil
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

// openSettings opens the settings' file, in the containers' folder or, without one, in the state
// folder. Without a state folder, where the secrets go, all is kept in memory.
func openSettings(ctx context.Context, cfg config, units systemd.Manager, folder string) (*settings.Store, error) {
	o := settings.Options{Track: nixos.GitCLI{}.Track, Units: cfg.units}
	if cfg.demo {
		list, err := units.Units(ctx)
		if err != nil {
			return nil, err
		}
		o.Units = nil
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
	return settings.Open(ctx, o), nil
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
		engines := containers.System()
		src := metrics.NewLinux(os.DirFS("/"), cfg.pciIDs, units, engines)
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
		byKind := map[string]images.Engine{}
		for _, e := range engines {
			if e, ok := e.(*containers.Engine); ok {
				byKind[e.Kind] = e
			}
		}
		runner = images.New(ctx, byKind, images.NewDistribution(), bus, cfg.images, cfg.built, cfg.logins, checkEvery)
	}
	st, err := openSettings(ctx, cfg, units, folder)
	if err != nil {
		return err
	}
	imgs := images.NewAuto(ctx, runner, st)

	al := alerts.New(st, cfg.alerts, alerts.Shoutrrr{})
	if cfg.demo {
		if al, err = alerts.NewDemo(st, st.First(), cfg.alerts); err != nil {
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

	failed := make(chan error, 1)
	go func() {
		slog.Info(meta.Name + " running at http://" + cfg.listen)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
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
