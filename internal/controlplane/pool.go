package controlplane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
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
	for _, field := range []struct {
		name              string
		value             *int
		fallback, maximum int
	}{
		{"tenant_slots", &result.TenantSlots, defaults.TenantSlots, 512},
		{"node_slots", &result.NodeSlots, defaults.NodeSlots, 512},
		{"admin_slots", &result.AdminSlots, defaults.AdminSlots, 128},
		{"relay_slots", &result.RelaySlots, defaults.RelaySlots, 512},
		{"background_slots", &result.BackgroundSlots, defaults.BackgroundSlots, 64},
		{"tenant_burst", &result.TenantBurst, defaults.TenantBurst, 10000},
		{"node_burst", &result.NodeBurst, defaults.NodeBurst, 10000},
		{"admin_burst", &result.AdminBurst, defaults.AdminBurst, 10000},
		{"relay_burst", &result.RelayBurst, defaults.RelayBurst, 10000},
		{"pool_acquire_timeout_ms", &result.PoolAcquireTimeoutMS, defaults.PoolAcquireTimeoutMS, 30000},
		{"query_timeout_ms", &result.QueryTimeoutMS, defaults.QueryTimeoutMS, 120000},
		{"node_refresh_interval_seconds", &result.NodeRefreshIntervalSecs, defaults.NodeRefreshIntervalSecs, 3600},
	} {
		if *field.value == 0 {
			*field.value = field.fallback
		}
		if *field.value < 1 || *field.value > field.maximum {
			return CapacityConfig{}, fmt.Errorf("capacity.%s must be 1..%d (zero selects the default)", field.name, field.maximum)
		}
	}
	for _, field := range []struct {
		name     string
		value    *float64
		fallback float64
	}{
		{"tenant_rps", &result.TenantRPS, defaults.TenantRPS}, {"node_rps", &result.NodeRPS, defaults.NodeRPS},
		{"admin_rps", &result.AdminRPS, defaults.AdminRPS}, {"relay_rps", &result.RelayRPS, defaults.RelayRPS},
	} {
		if *field.value == 0 {
			*field.value = field.fallback
		}
		if math.IsNaN(*field.value) || math.IsInf(*field.value, 0) || *field.value < .1 || *field.value > 10000 {
			return CapacityConfig{}, fmt.Errorf("capacity.%s must be finite and 0.1..10000 (zero selects the default)", field.name)
		}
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
		config.ConnConfig.RuntimeParams["statement_timeout"] = strconv.Itoa(settings.QueryTimeoutMS)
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
