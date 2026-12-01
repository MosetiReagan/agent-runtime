package main

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/controlplane"
	"github.com/MosetiReagan/runstead/internal/observability"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/server"
)

type config struct {
	Socket          string                       `json:"socket"`
	Listen          string                       `json:"listen"`
	TLSCertificate  string                       `json:"tls_certificate"`
	TLSKey          string                       `json:"tls_key"`
	PostgresService string                       `json:"postgres_service"`
	AdminSHA256     string                       `json:"admin_sha256"`
	RelayKey        string                       `json:"relay_signing_key,omitempty"`
	Billing         *controlplane.BillingConfig  `json:"billing,omitempty"`
	Images          *controlplane.ImageConfig    `json:"images,omitempty"`
	Trace           *observability.TraceConfig   `json:"trace,omitempty"`
	TrustedProxies  []string                     `json:"trusted_proxies,omitempty"`
	Capacity        *controlplane.CapacityConfig `json:"capacity,omitempty"`
}

func main() { os.Exit(run()) }

func run() int {
	path := flag.String("config", "/etc/agent-runtime/control-plane.json", "protected config file")
	flag.Parse()
	c, err := readConfig(*path)
	if err != nil {
		slog.Error("control plane configuration", "error", err)
		return 1
	}

	var listener net.Listener
	if c.Socket != "" {
		listener, err = server.ListenPrivateUnix(c.Socket)
	} else {
		listener, err = net.Listen("tcp", c.Listen)
	}
	if err != nil {
		slog.Error("control plane listen", "error", err)
		return 1
	}
	defer listener.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := controlplane.OpenPostgresWithCapacity(ctx, c.PostgresService, c.Capacity)
	if err != nil {
		slog.Error("control plane database configuration unavailable", "error", err)
		return 1
	}
	defer db.Close()
	admission, err := controlplane.NewAdmissionWithCapacity(c.TrustedProxies, c.Capacity)
	if err != nil {
		slog.Error("control plane admission configuration", "error", err)
		return 1
	}
	capacity, err := controlplane.NormalizeCapacityConfig(c.Capacity)
	if err != nil {
		slog.Error("control plane capacity configuration", "error", err)
		return 1
	}
	handler := controlplane.Server{DB: db, AdminDigest: strings.ToLower(c.AdminSHA256), Admission: admission, Capacity: capacity}
	handler.StartAdmission(ctx)
	if c.RelayKey != "" {
		key, err := security.ReadEd25519Private(c.RelayKey)
		if err != nil {
			slog.Error("relay signing key unavailable", "error", err)
			return 1
		}
		handler.Relay = controlplane.NewRelay(key)
		defer handler.Relay.Close()
	}
	if c.Images != nil {
		handler.Images, err = controlplane.NewImages(*c.Images)
		if err != nil {
			slog.Error("image registry configuration", "error", err)
			return 1
		}
	}
	handler.Metrics = observability.New()
	if c.Trace != nil {
		handler.Metrics.Trace, err = observability.NewTrace(*c.Trace)
		if err != nil {
			slog.Error("control plane trace configuration", "error", err)
			return 1
		}
	}
	httpServer := &http.Server{
		Handler: handler.Metrics.Observe(&handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 330 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if handler.Metrics.Trace != nil {
		go handler.Metrics.Trace.Run(ctx)
	}
	if c.Billing != nil {
		billing, err := controlplane.NewBilling(handler.DB, *c.Billing)
		if err != nil {
			slog.Error("billing configuration unavailable", "error", err)
			return 1
		}
		go billing.Run(ctx)
	}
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
	if c.Socket != "" {
		err = httpServer.Serve(listener)
	} else {
		err = httpServer.ServeTLS(listener, c.TLSCertificate, c.TLSKey)
	}
	if ctx.Err() != nil {
		<-shutdownDone
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("control plane server", "error", err)
		return 1
	}
	return 0
}

func readConfig(path string) (config, error) {
	var c config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 1<<20 {
		return c, errors.New("control plane configuration must be a protected regular file no larger than 1 MiB")
	}
	owner := int(info.Sys().(*syscall.Stat_t).Uid)
	if owner != 0 && owner != os.Geteuid() {
		return c, errors.New("control plane configuration has an unexpected owner")
	}
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, fmt.Errorf("invalid control plane configuration: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return c, errors.New("invalid control plane configuration: multiple JSON values")
	}
	if !security.ID(c.PostgresService) {
		return c, errors.New("invalid control plane configuration: postgres_service is required")
	}
	digest, err := hex.DecodeString(c.AdminSHA256)
	if err != nil || len(digest) != 32 {
		return c, errors.New("admin_sha256 must be a 64-hex SHA-256 digest")
	}
	switch {
	case c.Socket != "" && c.Listen == "" && security.UnixSocketPath(c.Socket) &&
		c.TLSCertificate == "" && c.TLSKey == "":
	case c.Listen != "" && c.Socket == "" && filepath.IsAbs(c.TLSCertificate) && filepath.IsAbs(c.TLSKey):
	default:
		return c, errors.New("configure socket as a clean Unix pathname of at most 107 bytes, or listen with absolute tls_certificate and tls_key paths")
	}
	return c, nil
}
