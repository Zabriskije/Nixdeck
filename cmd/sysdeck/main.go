// Command sysdeck runs the web app.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zabriskije/sysdeck/internal/meta"
	"github.com/zabriskije/sysdeck/internal/server"
	"github.com/zabriskije/sysdeck/internal/ui"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:9898", "address to listen on")
	flag.Parse()

	if err := run(*listen); err != nil {
		slog.Error(meta.Name+" stopped", "error", err)
		os.Exit(1)
	}
}

func run(listen string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              listen,
		Handler:           server.New(ui.Files()),
		ReadHeaderTimeout: 10 * time.Second,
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
