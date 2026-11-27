package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"example.org/agent-runtime/internal/machine"
	rt "example.org/agent-runtime/internal/runtime"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/internal/storage"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Key struct {
	Tenant string `json:"tenant"`
	SHA256 string `json:"sha256"`
}
type Server struct {
	Engine      *rt.Engine
	Keys        []Key
	Checkpoints storage.Store
	Disk        func(string) string
	mu          sync.Mutex
	rates       map[string]*bucket
}
type bucket struct {
	start time.Time
	n     int
}

func (s *Server) tenant(r *http.Request) string {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" || len(raw) > 256 {
		return ""
	}
	digest := sha256.Sum256([]byte(raw))
	const hexchars = "0123456789abcdef"
	encoded := make([]byte, 64)
	for i, b := range digest {
		encoded[i*2] = hexchars[b>>4]
		encoded[i*2+1] = hexchars[b&15]
	}
	tenant := ""
	for _, k := range s.Keys {
		if len(k.SHA256) == 64 && subtle.ConstantTimeCompare(encoded, []byte(k.SHA256)) == 1 {
			tenant = k.Tenant
		}
	}
	return tenant
}
func (s *Server) fail(w http.ResponseWriter, status int, code, request string) {
	protocol.JSON(w, status, api.Error{Code: code, Message: strings.ReplaceAll(strings.ToLower(code), "_", " "), RequestID: request})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	request, _ := security.RandomID()
	w.Header().Set("X-Request-ID", request)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/v1/health" && r.Method == "GET" {
		protocol.JSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	tenant := s.tenant(r)
	if !security.ID(tenant) {
		s.fail(w, 401, "UNAUTHORIZED", request)
		return
	}
	s.mu.Lock()
	if s.rates == nil {
		s.rates = map[string]*bucket{}
	}
	b := s.rates[tenant]
	if b == nil || time.Since(b.start) > time.Minute {
		b = &bucket{start: time.Now()}
		s.rates[tenant] = b
	}
	b.n++
	allowed := b.n <= 300
	s.mu.Unlock()
	if !allowed {
		s.fail(w, 429, "RATE_LIMITED", request)
		return
	}
	slog.Info("api request", "request_id", request, "tenant", tenant, "method", r.Method, "path", r.URL.Path)
	if r.URL.Path == "/v1/version" && r.Method == "GET" {
		protocol.JSON(w, 200, map[string]string{"version": api.Version})
		return
	}
	if r.URL.Path == "/metrics" {
		http.Error(w, "metrics not implemented", 501)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "v1" || parts[1] != "machines" {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 {
		switch r.Method {
		case "GET":
			list, e := s.Engine.Store.List(tenant)
			if e != nil {
				s.fail(w, 500, "STORE_ERROR", request)
				return
			}
			protocol.JSON(w, 200, map[string]any{"machines": list})
		case "POST":
			var req api.CreateRequest
			if protocol.Decode(w, r, &req) != nil {
				s.fail(w, 400, "INVALID_REQUEST", request)
				return
			}
			m, e := s.Engine.Create(r.Context(), tenant, r.Header.Get("Idempotency-Key"), req)
			if e != nil {
				s.fail(w, 409, "PROVISIONING_FAILED", request)
				return
			}
			protocol.JSON(w, 201, m)
		default:
			s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
		}
		return
	}
	id := parts[2]
	m, e := s.Engine.Store.Get(id, tenant)
	if e != nil {
		if errors.Is(e, machine.ErrNotFound) {
			s.fail(w, 404, "NOT_FOUND", request)
		} else {
			s.fail(w, 500, "STORE_ERROR", request)
		}
		return
	}
	if len(parts) == 3 {
		switch r.Method {
		case "GET":
			protocol.JSON(w, 200, m)
		case "DELETE":
			m, e = s.Engine.Action(r.Context(), id, tenant, "delete")
			if e != nil {
				s.fail(w, 409, "DELETE_FAILED", request)
				return
			}
			protocol.JSON(w, 200, m)
		default:
			s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
		}
		return
	}
	action := parts[3]
	if len(parts) == 4 && r.Method == "POST" && (action == "start" || action == "stop" || action == "restart") {
		if action == "restart" {
			_, e = s.Engine.Action(r.Context(), id, tenant, "stop")
			if e == nil {
				m, e = s.Engine.Action(r.Context(), id, tenant, "start")
			}
		} else {
			m, e = s.Engine.Action(r.Context(), id, tenant, action)
		}
		if e != nil {
			s.fail(w, 409, "LIFECYCLE_FAILED", request)
			return
		}
		protocol.JSON(w, 200, m)
		return
	}
	if action == "checkpoints" {
		if s.Disk == nil {
			s.fail(w, 501, "CHECKPOINTS_UNAVAILABLE", request)
			return
		}
		if len(parts) == 4 && r.Method == "GET" {
			value, e := s.Checkpoints.List(m)
			if e != nil {
				s.fail(w, 500, "CHECKPOINT_ERROR", request)
				return
			}
			protocol.JSON(w, 200, map[string]any{"checkpoints": value})
			return
		}
		if len(parts) == 4 && r.Method == "POST" {
			value, e := s.Checkpoints.Create(r.Context(), m, s.Disk(id))
			if e != nil {
				s.fail(w, 409, "CHECKPOINT_ERROR", request)
				return
			}
			protocol.JSON(w, 201, value)
			return
		}
		if len(parts) == 6 && parts[5] == "restore" && r.Method == "POST" {
			if e = s.Checkpoints.Restore(r.Context(), m, parts[4], s.Disk(id)); e != nil {
				s.fail(w, 409, "RESTORE_FAILED", request)
				return
			}
			protocol.JSON(w, 200, map[string]string{"status": "restored"})
			return
		}
	}
	path := ""
	switch {
	case action == "exec" && len(parts) == 4 && r.Method == "POST":
		path = "/exec"
	case action == "executions" && len(parts) == 5 && r.Method == "GET":
		path = "/executions/" + url.PathEscape(parts[4])
	case action == "executions" && len(parts) == 6 && parts[5] == "cancel" && r.Method == "POST":
		path = "/executions/" + url.PathEscape(parts[4]) + "/cancel"
	case action == "files" && len(parts) == 4 && (r.Method == "GET" || r.Method == "POST" || r.Method == "DELETE"):
		path = "/files?" + r.URL.RawQuery
	default:
		http.NotFound(w, r)
		return
	}
	g, e := s.Engine.Guest(id, tenant)
	if e != nil {
		s.fail(w, 409, "GUEST_UNAVAILABLE", request)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, protocol.MaxBody)
	resp, e := g.Do(r.Context(), r.Method, path, r.Body)
	if e != nil {
		s.fail(w, 502, "GUEST_ERROR", request)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, io.LimitReader(resp.Body, protocol.MaxBody))
}
func (s *Server) Reconcile(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Engine.Reconcile(ctx)
		}
	}
}

var _ = json.Valid
