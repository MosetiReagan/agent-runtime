package main

import (
	"context"
	"encoding/json"
	"example.org/agent-runtime/internal/controlplane"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	path := flag.String("config", "/etc/agent-runtime/control-plane.json", "protected config file")
	flag.Parse()
	f, e := os.Open(*path)
	if e != nil {
		slog.Error("config unavailable")
		os.Exit(1)
	}
	defer f.Close()
	var c struct {
		Socket          string `json:"socket"`
		PostgresService string `json:"postgres_service"`
		AdminSHA256     string `json:"admin_sha256"`
	}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || !filepath.IsAbs(c.Socket) || len(c.AdminSHA256) != 64 {
		slog.Error("invalid config")
		os.Exit(1)
	}
	if os.MkdirAll(filepath.Dir(c.Socket), 0700) != nil {
		os.Exit(1)
	}
	l, e := net.Listen("unix", c.Socket)
	if e != nil {
		slog.Error("socket unavailable")
		os.Exit(1)
	}
	defer os.Remove(c.Socket)
	os.Chmod(c.Socket, 0600)
	server := &http.Server{Handler: controlplane.Server{DB: controlplane.Postgres{Service: c.PostgresService}, AdminDigest: c.AdminSHA256}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	if e = server.Serve(l); e != nil && e != http.ErrServerClosed {
		slog.Error("server failed", "error", e)
		os.Exit(1)
	}
}
