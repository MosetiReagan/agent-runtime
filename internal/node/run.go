package node

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/machine"
	"example.org/agent-runtime/internal/observability"
	rt "example.org/agent-runtime/internal/runtime"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/server"
	"example.org/agent-runtime/internal/storage"
	"example.org/agent-runtime/internal/virtualization/firecracker"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type Config struct {
	Socket      string                `json:"socket"`
	Metadata    string                `json:"metadata"`
	Checkpoints string                `json:"checkpoints"`
	MaxCPU      int                   `json:"max_cpu"`
	MaxMemoryMB int                   `json:"max_memory_mb"`
	MaxDiskGB   int                   `json:"max_disk_gb,omitempty"`
	Keys        []server.Key          `json:"api_keys"`
	Backend     firecracker.Config    `json:"backend"`
	Backups     *storage.BackupConfig `json:"backups,omitempty"`
}

func Main() int {
	flags := flag.NewFlagSet("host-agent", flag.ContinueOnError)
	path := flags.String("config", "/etc/agent-runtime/host.json", "root-owned configuration")
	if flags.Parse(os.Args[1:]) != nil {
		return 2
	}
	f, e := os.Open(*path)
	if e != nil {
		slog.Error("config unavailable")
		return 1
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		slog.Error("config must be a protected root-owned regular file")
		return 1
	}
	var c Config
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || c.MaxCPU < 1 || c.MaxMemoryMB < 128 || c.MaxDiskGB < 0 ||
		!filepath.IsAbs(c.Socket) || filepath.Clean(c.Socket) != c.Socket || len(c.Keys) == 0 {
		slog.Error("invalid config")
		return 1
	}
	for _, k := range c.Keys {
		_, hashErr := hex.DecodeString(k.SHA256)
		if !security.ID(k.Tenant) || len(k.SHA256) != 64 || hashErr != nil {
			slog.Error("invalid key mapping")
			return 1
		}
	}
	store, e := machine.Open(c.Metadata)
	if e != nil {
		slog.Error("metadata unavailable", "error", e)
		return 1
	}
	defer store.Close()
	backend, e := firecracker.New(c.Backend)
	if e != nil {
		slog.Error("backend unavailable", "error", e)
		return 1
	}
	defer backend.Close()
	var backups *storage.Backups
	if c.Backups != nil {
		backups, e = storage.OpenBackups(*c.Backups)
		if e != nil {
			slog.Error("backups unavailable", "error", e)
			return 1
		}
	}
	engine := &rt.Engine{Store: store, Backend: backend, MaxCPU: c.MaxCPU, MaxMemoryMB: c.MaxMemoryMB, MaxDiskGB: c.MaxDiskGB}
	metrics := observability.New()
	handler := &server.Server{
		Engine: engine, Keys: c.Keys, Checkpoints: storage.Store{Root: c.Checkpoints},
		Backups: backups, Disk: backend.Disk, Metrics: metrics,
	}
	listener, e := listenUnix(c.Socket)
	if e != nil {
		slog.Error("listen failed", "error", e)
		return 1
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go handler.Reconcile(ctx)
	if backups != nil {
		go pruneBackups(ctx, backups)
	}
	httpServer := &http.Server{Handler: metrics.Observe(handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 310 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdown); err != nil {
			_ = httpServer.Close()
		}
	}()
	slog.Info("local runtime listening", "socket", c.Socket)
	e = httpServer.Serve(listener)
	if ctx.Err() != nil {
		<-shutdownDone
	}
	if e != nil && !errors.Is(e, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	return 0
}

func pruneBackups(ctx context.Context, backups *storage.Backups) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := backups.Prune(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("prune expired backups", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func listenUnix(path string) (*net.UnixListener, error) {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(parent)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return nil, errors.New("socket directory must be root-owned and protected against changes")
	}
	info, err = os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
			return nil, errors.New("cannot replace an unowned socket path")
		}
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			conn.Close()
			return nil, errors.New("runtime socket is already active")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}
