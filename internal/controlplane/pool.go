package controlplane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type trafficClass int

const (
	tenantTraffic trafficClass = iota
	nodeTraffic
	adminTraffic
	relayTraffic
	backgroundTraffic
)

var classNames = [...]string{"tenant", "node", "admin", "relay", "background"}
var classLimits = [...]int32{16, 8, 4, 4, 4}

// CapacityConfig makes the control plane's admission and pool budget explicit.
// Zero-valued fields inherit conservative defaults; invalid negative or
// excessive values are rejected at startup.
type CapacityConfig struct {
	TenantSlots             int     `json:"tenant_slots,omitempty"`
	NodeSlots               int     `json:"node_slots,omitempty"`
	AdminSlots              int     `json:"admin_slots,omitempty"`
	RelaySlots              int     `json:"relay_slots,omitempty"`
	BackgroundSlots         int     `json:"background_slots,omitempty"`
	TenantRPS               float64 `json:"tenant_rps,omitempty"`
	NodeRPS                 float64 `json:"node_rps,omitempty"`
	AdminRPS                float64 `json:"admin_rps,omitempty"`
	RelayRPS                float64 `json:"relay_rps,omitempty"`
	TenantBurst             int     `json:"tenant_burst,omitempty"`
	NodeBurst               int     `json:"node_burst,omitempty"`
	AdminBurst              int     `json:"admin_burst,omitempty"`
	RelayBurst              int     `json:"relay_burst,omitempty"`
	PoolAcquireTimeoutMS    int     `json:"pool_acquire_timeout_ms,omitempty"`
	QueryTimeoutMS          int     `json:"query_timeout_ms,omitempty"`
	NodeRefreshIntervalSecs int     `json:"node_refresh_interval_seconds,omitempty"`
}

func DefaultCapacityConfig() CapacityConfig {
	return CapacityConfig{
		TenantSlots: 16, NodeSlots: 8, AdminSlots: 4, RelaySlots: 4, BackgroundSlots: 4,
		TenantRPS: 10, NodeRPS: 100, AdminRPS: 20, RelayRPS: 10,
		TenantBurst: 40, NodeBurst: 400, AdminBurst: 100, RelayBurst: 40,
		PoolAcquireTimeoutMS: 250, QueryTimeoutMS: 10000, NodeRefreshIntervalSecs: 5,
	}
}

func NormalizeCapacityConfig(input *CapacityConfig) (CapacityConfig, error) {
	defaults := DefaultCapacityConfig()
	if input == nil {
		return defaults, nil
	}
	result := *input
	intFields := []*int{
		&result.TenantSlots, &result.NodeSlots, &result.AdminSlots, &result.RelaySlots, &result.BackgroundSlots,
		&result.TenantBurst, &result.NodeBurst, &result.AdminBurst, &result.RelayBurst,
		&result.PoolAcquireTimeoutMS, &result.QueryTimeoutMS, &result.NodeRefreshIntervalSecs,
	}
	defaultInts := []int{
		defaults.TenantSlots, defaults.NodeSlots, defaults.AdminSlots, defaults.RelaySlots, defaults.BackgroundSlots,
		defaults.TenantBurst, defaults.NodeBurst, defaults.AdminBurst, defaults.RelayBurst,
		defaults.PoolAcquireTimeoutMS, defaults.QueryTimeoutMS, defaults.NodeRefreshIntervalSecs,
	}
	for i, field := range intFields {
		if *field == 0 {
			*field = defaultInts[i]
		}
	}
	if result.TenantRPS == 0 {
		result.TenantRPS = defaults.TenantRPS
	}
	if result.NodeRPS == 0 {
		result.NodeRPS = defaults.NodeRPS
	}
	if result.AdminRPS == 0 {
		result.AdminRPS = defaults.AdminRPS
	}
	if result.RelayRPS == 0 {
		result.RelayRPS = defaults.RelayRPS
	}
	if result.TenantSlots < 1 || result.TenantSlots > 512 || result.NodeSlots < 1 || result.NodeSlots > 512 ||
		result.AdminSlots < 1 || result.AdminSlots > 128 || result.RelaySlots < 1 || result.RelaySlots > 512 ||
		result.BackgroundSlots < 1 || result.BackgroundSlots > 64 || result.TenantBurst < 1 || result.TenantBurst > 10000 ||
		result.NodeBurst < 1 || result.NodeBurst > 10000 || result.AdminBurst < 1 || result.AdminBurst > 10000 ||
		result.RelayBurst < 1 || result.RelayBurst > 10000 || result.TenantRPS < 0.1 || result.TenantRPS > 10000 ||
		result.NodeRPS < 0.1 || result.NodeRPS > 10000 || result.AdminRPS < 0.1 || result.AdminRPS > 10000 ||
		result.RelayRPS < 0.1 || result.RelayRPS > 10000 || result.PoolAcquireTimeoutMS < 1 || result.PoolAcquireTimeoutMS > 30000 ||
		result.QueryTimeoutMS < 1 || result.QueryTimeoutMS > 120000 || result.NodeRefreshIntervalSecs < 1 || result.NodeRefreshIntervalSecs > 3600 {
		return CapacityConfig{}, errors.New("capacity settings are outside supported bounds")
	}
	return result, nil
}

type databaseClassKey struct{}

type databasePools struct {
	pool     [5]*pgxpool.Pool
	timeouts [5]atomic.Uint64
	capacity CapacityConfig
}

// Postgres instances may be copied; all copies share explicitly owned pools.
// OpenPostgres must be called once by the service, and Close during shutdown.
type Postgres struct{ pools *databasePools }

func OpenPostgres(ctx context.Context, service string) (Postgres, error) {
	return OpenPostgresWithCapacity(ctx, service, nil)
}

func OpenPostgresWithCapacity(ctx context.Context, service string, capacity *CapacityConfig) (Postgres, error) {
	var db Postgres
	if !security.ID(service) {
		return db, errors.New("invalid PostgreSQL service name")
	}
	settings, err := NormalizeCapacityConfig(capacity)
	if err != nil {
		return db, err
	}
	db.pools = &databasePools{capacity: settings}
	poolLimits := [...]int{settings.TenantSlots, settings.NodeSlots, settings.AdminSlots, settings.RelaySlots, settings.BackgroundSlots}
	for class, maximum := range poolLimits {
		config, err := pgxpool.ParseConfig("service=" + service)
		if err != nil {
			db.Close()
			return Postgres{}, errors.New("invalid PostgreSQL service configuration")
		}
		config.MaxConns, config.MinConns = int32(maximum), 0
		config.MaxConnLifetime, config.MaxConnIdleTime = 30*time.Minute, 5*time.Minute
		config.ConnConfig.ConnectTimeout = 3 * time.Second
		config.ConnConfig.RuntimeParams["application_name"] = "runstead-" + classNames[class]
		config.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			db.Close()
			return Postgres{}, errors.New("cannot initialize PostgreSQL pool")
		}
		db.pools.pool[class] = pool
	}
	return db, nil
}

func (p Postgres) Close() {
	if p.pools != nil {
		for _, pool := range p.pools.pool {
			if pool != nil {
				pool.Close()
			}
		}
	}
}

func (p Postgres) Query(ctx context.Context, sql string, vars map[string]string) (json.RawMessage, error) {
	if p.pools == nil {
		return nil, errors.New("PostgreSQL pools are not initialized")
	}
	class, ok := ctx.Value(databaseClassKey{}).(trafficClass)
	if !ok || class < tenantTraffic || class > backgroundTraffic {
		class = backgroundTraffic
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.pools.capacity.QueryTimeoutMS)*time.Millisecond)
	defer cancel()
	wait, stop := context.WithTimeout(ctx, time.Duration(p.pools.capacity.PoolAcquireTimeoutMS)*time.Millisecond)
	connection, err := p.pools.pool[class].Acquire(wait)
	stop()
	if err != nil {
		p.pools.timeouts[class].Add(1)
		return nil, err
	}
	defer connection.Release()
	args := make(pgx.NamedArgs, len(vars))
	for name, value := range vars {
		args[name] = value
	}
	var raw []byte
	// Exec mode supplies string variables as text; the fixed SQL performs all
	// explicit casts. No value is ever interpolated into SQL source text.
	err = connection.QueryRow(ctx, sql, pgx.QueryExecModeExec, args).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return json.RawMessage("null"), nil
	}
	if err != nil {
		if ctx.Err() != nil {
			p.pools.timeouts[class].Add(1)
		}
		return nil, err
	}
	if raw == nil {
		return json.RawMessage("null"), nil
	}
	if len(raw) > 16<<20 || !json.Valid(raw) {
		return nil, errors.New("invalid or oversized database JSON result")
	}
	return json.RawMessage(raw), nil
}

func (p Postgres) writeMetrics(w io.Writer) {
	if p.pools == nil {
		return
	}
	for class, pool := range p.pools.pool {
		stat := pool.Stat()
		fmt.Fprintf(w, "runstead_database_connections{class=%q} %d\nrunstead_database_acquired{class=%q} %d\n"+
			"runstead_database_max_connections{class=%q} %d\nrunstead_database_acquire_wait_seconds_total{class=%q} %g\n"+
			"runstead_database_timeouts_total{class=%q} %d\n", classNames[class], stat.TotalConns(),
			classNames[class], stat.AcquiredConns(), classNames[class], stat.MaxConns(),
			classNames[class], stat.AcquireDuration().Seconds(), classNames[class], p.pools.timeouts[class].Load())
	}
}
