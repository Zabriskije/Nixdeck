// Command sysdeck runs the web app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/meta"
	"github.com/zabriskije/sysdeck/internal/metrics"
	"github.com/zabriskije/sysdeck/internal/server"
	"github.com/zabriskije/sysdeck/internal/systemd"
	"github.com/zabriskije/sysdeck/internal/ui"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:9898", "address to listen on")
	demo := flag.Bool("demo", false, "show made-up services instead of the system's (no systemd needed)")
	flag.Parse()

	if err := run(*listen, *demo); err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
}

func run(listen string, demo bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var units systemd.Manager
	var stats metrics.Source
	if demo {
		units = systemd.NewDemo(ctx, 3*time.Second)
		stats = metrics.NewDemo(ctx, units, 2*time.Second)
	} else {
		bus, err := systemd.Connect(ctx)
		if err != nil {
			return fmt.Errorf("%w (no systemd here? run with -demo)", err)
		}
		defer func() { _ = bus.Close() }()
		units = bus
		stats = metrics.NewLinux(ctx, os.DirFS("/"), units, containers.System(), 2*time.Second)
	}

	srv := &http.Server{
		Addr:              listen,
		Handler:           server.New(ui.Files(), units, stats),
		ReadHeaderTimeout: 10 * time.Second,
		// Requests end with the app, so the live streams close and Shutdown need not wait them out.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	failed := make(chan error, 1)
	go func() {
		slog.Info(meta.Name+" listening", "address", listen)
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
