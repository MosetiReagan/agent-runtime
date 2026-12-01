package node

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/MosetiReagan/runstead/internal/audit"
	"github.com/MosetiReagan/runstead/internal/controlplane"
	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/observability"
	"github.com/MosetiReagan/runstead/internal/relay"
	rt "github.com/MosetiReagan/runstead/internal/runtime"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/server"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/internal/virtualization/firecracker"
	"github.com/MosetiReagan/runstead/pkg/api"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Config struct {
	Socket           string                     `json:"socket"`
	Metadata         string                     `json:"metadata"`
	Checkpoints      string                     `json:"checkpoints"`
	MaxCPU           int                        `json:"max_cpu"`
	MaxMemoryMB      int                        `json:"max_memory_mb"`
	MaxDiskGB        int                        `json:"max_disk_gb,omitempty"`
	Keys             []server.Key               `json:"api_keys"`
	Backend          firecracker.Config         `json:"backend"`
	Backups          *storage.BackupConfig      `json:"backups,omitempty"`
	Hosted           *HostedConfig              `json:"hosted,omitempty"`
	GatewayUser      string                     `json:"api_gateway_user,omitempty"`
	RelayKey         string                     `json:"relay_public_key,omitempty"`
	AuditLog         string                     `json:"audit_log,omitempty"`
	MetadataPostgres *postgresConfig            `json:"metadata_postgres,omitempty"`
	Trace            *observability.TraceConfig `json:"trace,omitempty"`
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
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 ||
		info.Sys().(*syscall.Stat_t).Uid != 0 || info.Size() > 1<<20 {
		slog.Error("config must be a protected root-owned regular file")
		return 1
	}
	c, e := decodeConfig(f)
	if e != nil {
		slog.Error("invalid config", "error", e)
		return 1
	}
	var authorizer *relay.Authorizer
	if c.RelayKey != "" {
		if c.Hosted == nil || c.GatewayUser == "" || !security.ID(c.Hosted.NodeID) {
			slog.Error("hosted guest relay requires a split API gateway and enrolled node")
			return 1
		}
		key, err := security.ReadEd25519Public(c.RelayKey)
		if err != nil {
			slog.Error("relay public key unavailable", "error", err)
			return 1
		}
		authorizer = &relay.Authorizer{ClusterKey: ed25519.PublicKey(key), Node: c.Hosted.NodeID}
	}
	store, e := openRepository(c)
	if e != nil {
		slog.Error("metadata unavailable", "error", e)
		return 1
	}
	defer store.Close()
	auditPath := c.AuditLog
	if auditPath == "" {
		auditPath = filepath.Join(c.Metadata, "audit.jsonl")
	}
	auditor, e := audit.Open(auditPath)
	if e != nil {
		slog.Error("runtime audit unavailable", "error", e)
		return 1
	}
	defer auditor.Close()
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
	if backups != nil {
		engine.DiskRecovery = func(ctx context.Context, m api.Machine, backup string) error {
			if err := backend.PrepareRestore(ctx, m); err != nil {
				return err
			}
			return backups.Restore(ctx, m, m.ID, backup, backend.Disk(m.ID))
		}
	}
	var hosted *hostedWorker
	if c.Hosted != nil {
		hosted, e = newHostedWorker(*c.Hosted, engine)
		if e != nil {
			slog.Error("hosted node configuration unavailable", "error", e)
			return 1
		}
		if c.Hosted.Images != nil {
			hosted.images, e = newImageCache(*c.Hosted.Images, backend)
			if e != nil {
				slog.Error("hosted image cache unavailable", "error", e)
				return 1
			}
		}
	}
	metrics := observability.New()
	metrics.Snapshot = func() (observability.Fleet, error) { return fleet(store) }
	engine.Transitioned = metrics.Transition
	if c.Trace != nil {
		metrics.Trace, e = observability.NewTrace(*c.Trace)
		if e != nil {
			slog.Error("trace configuration unavailable", "error", e)
			return 1
		}
		engine.ObserveOperation = metrics.Trace.Lifecycle
	}
	handler := &server.Server{
		Engine: engine, Keys: c.Keys, Checkpoints: storage.Store{Root: c.Checkpoints},
		Backups: backups, Disk: backend.Disk, Metrics: metrics, Relay: authorizer, Audit: auditor,
	}
	listener, e := listen(c)
	if e != nil {
		slog.Error("listen failed", "error", e)
		return 1
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if metrics.Trace != nil {
		go metrics.Trace.Run(ctx)
	}
	go handler.Reconcile(ctx)
	if backups != nil {
		go pruneBackups(ctx, backups)
		go replicateBackups(ctx, backups)
	}
	if hosted != nil {
		go hosted.run(ctx)
	}
	httpServer := &http.Server{Handler: metrics.Observe(handler), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 320 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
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

func decodeConfig(r io.Reader) (Config, error) {
	var c Config
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("invalid supervisor configuration: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return Config{}, errors.New("invalid supervisor configuration: multiple JSON values")
	}
	if c.MaxCPU < 1 || c.MaxMemoryMB < 128 ||
		c.MaxDiskGB < 0 || len(c.Keys) == 0 {
		return Config{}, errors.New("invalid supervisor configuration")
	}
	paths := []string{c.Socket, c.Metadata}
	if c.Checkpoints != "" {
		paths = append(paths, c.Checkpoints)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return Config{}, errors.New("supervisor paths must be absolute and clean")
		}
	}
	seen := make(map[string]string)
	for i, k := range c.Keys {
		digest := strings.ToLower(k.SHA256)
		_, hashErr := hex.DecodeString(digest)
		if !security.ID(k.Tenant) || len(digest) != 64 || hashErr != nil {
			return Config{}, errors.New("invalid tenant key mapping")
		}
		if tenant, exists := seen[digest]; exists && tenant != k.Tenant {
			return Config{}, errors.New("a credential digest must identify a single tenant")
		}
		seen[digest] = k.Tenant
		c.Keys[i].SHA256 = digest
	}
	return c, nil
}

func listen(c Config) (net.Listener, error) {
	if c.GatewayUser == "" {
		return server.ListenPrivateUnix(c.Socket)
	}
	account, err := user.Lookup(c.GatewayUser)
	if err != nil {
		return nil, err
	}
	uid, uidErr := strconv.Atoi(account.Uid)
	gid, gidErr := strconv.Atoi(account.Gid)
	if uidErr != nil || gidErr != nil || uid <= 0 || gid <= 0 {
		return nil, errors.New("invalid gateway service account")
	}
	return server.ListenGatewayUnix(c.Socket, uid, gid)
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

type postgresConfig struct {
	Service     string `json:"service"`
	Namespace   string `json:"namespace"`
	ImportFiles bool   `json:"import_files,omitempty"`
}

func openRepository(c Config) (machine.Repository, error) {
	local, err := machine.Open(c.Metadata)
	if err != nil {
		return nil, err
	}
	if c.MetadataPostgres == nil {
		if err := local.CheckLocalMode(); err != nil {
			local.Close()
			return nil, err
		}
		return local, nil
	}
	db, err := controlplane.OpenPostgres(context.Background(), c.MetadataPostgres.Service)
	if err != nil {
		local.Close()
		return nil, err
	}
	repository, err := machine.OpenPostgres(context.Background(), local, db.Query, c.MetadataPostgres.Namespace, c.MetadataPostgres.ImportFiles)
	if err != nil {
		db.Close()
		local.Close()
		return nil, err
	}
	return &ownedPostgresRepository{Repository: repository, database: db}, nil
}

type ownedPostgresRepository struct {
	machine.Repository
	database controlplane.Postgres
}

func (p *ownedPostgresRepository) Close() error {
	p.database.Close()
	return p.Repository.Close()
}

func replicateBackups(ctx context.Context, backups *storage.Backups) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := backups.Replicate(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("replicate backup", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func fleet(store machine.Repository) (observability.Fleet, error) {
	list, err := store.List(context.Background(), "")
	if err != nil {
		return observability.Fleet{}, err
	}
	state := observability.Fleet{States: make(map[api.State]int)}
	now := time.Now()
	for _, m := range list {
		state.States[m.State]++
		state.RunningMillis += m.RuntimeAt(now)
		if m.State != api.Destroyed {
			state.CPU += m.Resources.CPU
			state.MemoryBytes += int64(m.Resources.MemoryMB) << 20
			state.DiskBytes += int64(m.Resources.DiskGB) << 30
		}
	}
	return state, nil
}
