package controlplane

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"time"

	"github.com/MosetiReagan/runstead/internal/relay"
)

type relayTarget struct {
	ID       string `json:"id"`
	Endpoint string `json:"endpoint"`
	Online   bool   `json:"online"`
}

func (p Postgres) relayTarget(ctx context.Context, tenant, machine, source string) (*relayTarget, error) {
	raw, err := p.Query(ctx, `SELECT jsonb_build_object('id', n.id, 'endpoint', n.endpoint,
 'online', n.enabled AND n.last_heartbeat > clock_timestamp() - interval '30 seconds')
 FROM machines m JOIN nodes n ON n.id=m.node_id
 WHERE m.id=:'machine' AND m.organization_id=:'tenant' AND m.state <> 'DESTROYED'
 AND (:'source'='' OR EXISTS (
   SELECT 1 FROM machines original WHERE original.id=:'source'
   AND original.organization_id=m.organization_id
 ));`, map[string]string{"tenant": tenant, "machine": machine, "source": source})
	if err != nil {
		return nil, err
	}
	var target *relayTarget
	err = json.Unmarshal(raw, &target)
	return target, err
}

type Relay struct {
	key       ed25519.PrivateKey
	transport *http.Transport
}

func NewRelay(key ed25519.PrivateKey) *Relay {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = 5 * time.Minute
	return &Relay{key: key, transport: transport}
}

func (r *Relay) Close() { r.transport.CloseIdleConnections() }

func (s Server) relayGuest(w http.ResponseWriter, request *http.Request, tenant, machine string) {
	if s.Relay == nil {
		fail(w, http.StatusServiceUnavailable, "GUEST_RELAY_UNAVAILABLE")
		return
	}
	target, err := s.DB.relayTarget(request.Context(), tenant, machine, request.URL.Query().Get("source_machine"))
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
		return
	}
	if target == nil {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	endpoint, err := relay.HTTPSOrigin(target.Endpoint)
	if err != nil || !target.Online {
		fail(w, http.StatusServiceUnavailable, "NODE_UNAVAILABLE")
		return
	}
	body, err := relay.Body(request)
	if errors.Is(err, relay.ErrBodyLimit) {
		fail(w, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE")
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "INVALID_REQUEST")
		return
	}
	capability, err := relay.Sign(s.Relay.key, tenant, target.ID, request, body, time.Now())
	if err != nil {
		fail(w, http.StatusInternalServerError, "RELAY_CAPABILITY_FAILED")
		return
	}
	relay.WithBody(request, body)
	proxy := &httputil.ReverseProxy{
		Transport: s.Relay.transport, FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(endpoint)
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Header = make(http.Header)
			pr.Out.Header.Set(relay.Header, capability)
			if trace := pr.In.Header.Get("Traceparent"); trace != "" {
				pr.Out.Header.Set("Traceparent", trace)
			}
			if contentType := pr.In.Header.Get("Content-Type"); contentType != "" {
				pr.Out.Header.Set("Content-Type", contentType)
			}
		},
		ModifyResponse: func(response *http.Response) error {
			// The public response uses the control-plane request ID. A node
			// cannot set cookies or redirect callers to a different origin.
			response.Header.Del("Set-Cookie")
			response.Header.Del("X-Request-ID")
			if response.StatusCode >= 300 && response.StatusCode < 400 {
				return errors.New("unexpected node redirect")
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			fail(w, http.StatusBadGateway, "NODE_RELAY_FAILED")
		},
	}
	proxy.ServeHTTP(w, request)
}
