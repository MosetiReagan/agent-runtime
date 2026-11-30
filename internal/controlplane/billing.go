package controlplane

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/MosetiReagan/runstead/internal/relay"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type BillingConfig struct {
	URL     string `json:"url"`
	KeyFile string `json:"key_file"`
	Source  string `json:"source"`
}

type Billing struct {
	DB       Postgres
	endpoint *url.URL
	key      []byte
	source   string
	client   *http.Client
}

func NewBilling(db Postgres, c BillingConfig) (*Billing, error) {
	if !security.ID(c.Source) {
		return nil, errors.New("billing source must uniquely identify the control plane")
	}

	endpoint, err := relay.HTTPSOrigin(c.URL)
	if err != nil {
		return nil, err
	}
	endpoint.Path = "/v1/runtime-usage"
	key, err := security.ReadKey(c.KeyFile, 32, true)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Billing{DB: db, endpoint: endpoint, key: key, source: c.Source, client: &http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type delivery struct {
	ID      int64           `json:"id"`
	Payload json.RawMessage `json:"payload"`
}

func (b *Billing) claim(ctx context.Context, lease string) (*delivery, error) {
	raw, err := b.DB.Query(ctx, `WITH selected AS (
 SELECT id FROM billing_outbox WHERE delivered_at IS NULL AND available_at<=clock_timestamp()
 AND (lease_until IS NULL OR lease_until<=clock_timestamp())
 ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED
 ), claimed AS (
 UPDATE billing_outbox SET lease_id=:'lease',lease_until=clock_timestamp()+interval '1 minute',
 attempts=attempts+1 WHERE id=(SELECT id FROM selected) RETURNING *
 )
 SELECT jsonb_build_object('id',c.id,'payload',c.payload || jsonb_build_object('tariff',(
 SELECT jsonb_build_object('currency',t.currency,'cpu_hour_micros',t.cpu_hour_micros,
 'memory_gib_hour_micros',t.memory_gib_hour_micros)
 FROM billing_tariffs t WHERE t.organization_id=c.organization_id AND t.effective_at<=u.period_end
 ORDER BY t.effective_at DESC LIMIT 1)))
 FROM claimed c JOIN usage_records u ON u.id=c.usage_record_id;`, map[string]string{"lease": lease})
	if err != nil {
		return nil, err
	}
	var event *delivery
	err = json.Unmarshal(raw, &event)
	return event, err
}

func (b *Billing) complete(ctx context.Context, id int64, lease string, delivered bool) error {
	outcome := `UPDATE billing_outbox SET lease_id=NULL,lease_until=NULL,
 available_at=clock_timestamp()+make_interval(secs => LEAST(900,(1 << LEAST(attempts,9))))
 WHERE id=:'id'::bigint AND lease_id=:'lease' AND delivered_at IS NULL`
	if delivered {
		outcome = `UPDATE billing_outbox SET lease_id=NULL, lease_until=NULL, delivered_at=clock_timestamp()
 WHERE id=:'id'::bigint AND lease_id=:'lease' AND delivered_at IS NULL`
	}
	_, err := b.DB.Query(ctx, "WITH updated AS ("+outcome+` RETURNING id) SELECT to_json(EXISTS(SELECT 1 FROM updated));`,
		map[string]string{"id": strconv.FormatInt(id, 10), "lease": lease})
	return err
}

func (b *Billing) send(ctx context.Context, event delivery) error {
	idempotency := b.source + "-usage-" + strconv.FormatInt(event.ID, 10)
	mac := hmac.New(sha256.New, b.key)
	_, _ = mac.Write([]byte(idempotency + "\n"))
	_, _ = mac.Write(event.Payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint.String(), bytes.NewReader(event.Payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotency)
	req.Header.Set("X-Runtime-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	res, err := b.client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("billing endpoint returned HTTP %d", res.StatusCode)
	}
	return nil
}

func (b *Billing) Run(ctx context.Context) {
	defer b.client.CloseIdleConnections()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		for attempts := 0; attempts < 32 && ctx.Err() == nil; attempts++ {
			available, err := b.deliver(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("hosted billing delivery", "error", err)
				}
				break
			}
			if !available {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *Billing) deliver(ctx context.Context) (bool, error) {
	lease, err := security.RandomID()
	if err != nil {
		return false, err
	}
	event, err := b.claim(ctx, lease)
	if err != nil || event == nil {
		return false, err
	}
	err = b.send(ctx, *event)
	return true, errors.Join(err, b.complete(ctx, event.ID, lease, err == nil))
}

func (s Server) organizationUsage(w http.ResponseWriter, r *http.Request, actor principal) {
	if actor.Role == "member" {
		fail(w, http.StatusForbidden, "FORBIDDEN")
		return
	}
	upper := time.Now().UTC()
	var err error
	if raw := r.URL.Query().Get("to"); raw != "" {
		upper, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			fail(w, http.StatusBadRequest, "INVALID_USAGE_RANGE")
			return
		}
	}
	lower := upper.AddDate(0, -1, 0)
	if raw := r.URL.Query().Get("from"); raw != "" {
		lower, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			fail(w, http.StatusBadRequest, "INVALID_USAGE_RANGE")
			return
		}
	}
	if !lower.Before(upper) || upper.Sub(lower) > 93*24*time.Hour {
		fail(w, http.StatusBadRequest, "INVALID_USAGE_RANGE")
		return
	}
	result, err := s.DB.Query(r.Context(), `WITH rated AS (
 SELECT u.cpu_milliseconds::numeric AS cpu_ms, u.memory_mb_milliseconds::numeric AS memory_ms,
 t.currency, t.cpu_hour_micros, t.memory_gib_hour_micros
 FROM usage_records u LEFT JOIN LATERAL (
 SELECT currency,cpu_hour_micros,memory_gib_hour_micros FROM billing_tariffs
 WHERE organization_id=u.organization_id AND effective_at<=u.period_end
 ORDER BY effective_at DESC LIMIT 1
 ) t ON true WHERE u.organization_id=:'tenant' AND u.period_end>=:'from'::timestamptz AND u.period_end<:'to'::timestamptz
 ), totals AS (
 SELECT currency,sum(cpu_ms) AS cpu_milliseconds,sum(memory_ms) AS memory_mb_milliseconds,
 round(sum(cpu_ms * cpu_hour_micros / 3600000 + memory_ms * memory_gib_hour_micros / 3686400000)) AS charge_micros
 FROM rated GROUP BY currency
 )
 SELECT jsonb_build_object('from',:'from','to',:'to','totals',COALESCE(jsonb_agg(to_jsonb(totals)), '[]'::jsonb)) FROM totals;`,
		map[string]string{"tenant": actor.Tenant, "from": lower.UTC().Format(time.RFC3339), "to": upper.UTC().Format(time.RFC3339)})
	output(w, result, err, http.StatusOK)
}

func (s Server) setTariff(w http.ResponseWriter, r *http.Request, tenant string) {
	var value struct {
		Effective time.Time `json:"effective_at"`
		Currency  string    `json:"currency"`
		CPU       int64     `json:"cpu_hour_micros"`
		Memory    int64     `json:"memory_gib_hour_micros"`
	}
	if protocol.Decode(w, r, &value) != nil || !value.Effective.After(time.Now()) ||
		len(value.Currency) != 3 || value.CPU < 0 || value.Memory < 0 {
		fail(w, http.StatusBadRequest, "INVALID_TARIFF")
		return
	}
	for _, letter := range value.Currency {
		if letter < 'A' || letter > 'Z' {
			fail(w, http.StatusBadRequest, "INVALID_TARIFF")
			return
		}
	}
	result, err := s.DB.Query(r.Context(), `WITH added AS (
 INSERT INTO billing_tariffs(organization_id,effective_at,currency,cpu_hour_micros,memory_gib_hour_micros)
 SELECT id,:'date'::timestamptz,:'currency',:'cpu'::bigint,:'memory'::bigint
 FROM organizations WHERE id=:'tenant' AND :'date'::timestamptz>clock_timestamp()
 ON CONFLICT DO NOTHING RETURNING *
 ), audit AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id)
 SELECT organization_id,'admin','tariff-add',organization_id,:'request' FROM added
 ) SELECT to_jsonb(added) FROM added;`,
		map[string]string{"tenant": tenant, "date": value.Effective.UTC().Format(time.RFC3339Nano), "currency": value.Currency,
			"cpu": strconv.FormatInt(value.CPU, 10), "memory": strconv.FormatInt(value.Memory, 10), "request": w.Header().Get("X-Request-ID")})
	output(w, result, err, http.StatusCreated)
}
