package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wiktor-jedski/achtung/internal/server"
)

//go:embed dist
var files embed.FS

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func listen(key, fallback string) (net.Listener, error) {
	addr := os.Getenv(key)
	if addr == "" {
		addr = fallback
	}
	return net.Listen("tcp", addr)
}

func run() error {
	cfg, err := server.Environment()
	if err != nil {
		return err
	}
	assets, err := fs.Sub(files, "dist")
	if err != nil {
		return err
	}
	public, err := listen("ACHTUNG_ADDR", "127.0.0.1:8080")
	if err != nil {
		return err
	}
	defer public.Close()
	private, err := listen("ACHTUNG_OPS_ADDR", "127.0.0.1:9090")
	if err != nil {
		return err
	}
	defer private.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s := server.New(cfg)
	app := &http.Server{Handler: s.Handler(assets), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16384}
	ops := &http.Server{Handler: s.Operations(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	failed := make(chan error, 2)
	go func() { failed <- app.Serve(public) }()
	go func() { failed <- ops.Serve(private) }()
	slog.Info("listening", "address", public.Addr().String(), "operations", private.Addr().String())
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	shutdown, stop := context.WithTimeout(context.Background(), 12*time.Second)
	defer stop()
	return errors.Join(err, s.Shutdown(shutdown), app.Shutdown(shutdown), ops.Shutdown(shutdown))
}
