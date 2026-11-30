package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/MosetiReagan/runstead/internal/audit"
	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/observability"
	"github.com/MosetiReagan/runstead/internal/relay"
	rt "github.com/MosetiReagan/runstead/internal/runtime"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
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
	Metrics     *observability.Metrics
	Engine      *rt.Engine
	Keys        []Key
	Checkpoints storage.Store
	Backups     *storage.Backups
	Disk        func(string) string
	Relay       *relay.Authorizer
	Audit       *audit.Log
	mu          sync.Mutex
	rates       map[string]*bucket
}
type bucket struct {
	start time.Time
	n     int
}

func (s *Server) tenant(r *http.Request) string {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || raw == "" || len(raw) > 256 {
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
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/v1/health" {
		if r.Method == http.MethodGet {
			protocol.JSON(w, 200, map[string]string{"status": "ok"})
		} else {
			w.Header().Set("Allow", "GET")
			s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
		}
		return
	}
	tenant := s.tenant(r)
	hosted := len(r.Header.Values(relay.Header)) != 0
	if hosted {
		var err error
		tenant, err = s.Relay.Authorize(r, time.Now())
		if err != nil {
			s.fail(w, http.StatusUnauthorized, "INVALID_CAPABILITY", request)
			return
		}
	}
	if !security.ID(tenant) {
		s.fail(w, 401, "UNAUTHORIZED", request)
		return
	}
	if allowed := api.RejectMethod(r.Method, r.URL.Path); allowed != "" {
		w.Header().Set("Allow", allowed)
		s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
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
	if s.Audit != nil && (r.Method == http.MethodPost || r.Method == http.MethodDelete || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		event := audit.Event{RequestID: request, Tenant: tenant, Path: r.URL.Path, Method: r.Method, Stage: "requested"}
		if err := s.Audit.Append(event); err != nil {
			slog.Error("append runtime audit", "request_id", request, "error", err)
			s.fail(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", request)
			return
		}
		response := &auditResponse{ResponseWriter: w}
		w = response
		defer func() {
			event.Stage = "responded"
			event.Status = response.status
			if err := s.Audit.Append(event); err != nil {
				slog.Error("complete runtime audit", "request_id", request, "error", err)
			}
		}()
	}
	slog.Info("api request", "request_id", request, "tenant", tenant, "method", r.Method, "path", r.URL.Path)
	if r.URL.Path == "/v1/version" && r.Method == "GET" {
		protocol.JSON(w, 200, api.BuildIdentity())
		return
	}
	if r.URL.Path == "/metrics" && r.Method == http.MethodGet {
		if s.Metrics == nil {
			s.fail(w, http.StatusServiceUnavailable, "METRICS_UNAVAILABLE", request)
			return
		}
		s.Metrics.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/v1/nodes" && r.Method == "GET" {
		protocol.JSON(w, 200, map[string]any{"nodes": []map[string]any{{"id": "local", "max_cpu": s.Engine.MaxCPU, "max_memory_mb": s.Engine.MaxMemoryMB, "backend": "firecracker", "status": "experimental"}}})
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "v1" || parts[1] != "machines" {
		s.fail(w, http.StatusNotFound, "NOT_FOUND", request)
		return
	}
	if len(parts) == 2 {
		switch r.Method {
		case "GET":
			after, limit, e := security.MachinePage(r.URL.RawQuery)
			if e != nil {
				s.fail(w, http.StatusBadRequest, "INVALID_PAGINATION", request)
				return
			}
			list, e := s.Engine.Store.ListPage(r.Context(), tenant, after, limit+1)
			if e != nil {
				s.fail(w, 500, "STORE_ERROR", request)
				return
			}
			next := ""
			if len(list) > limit {
				next, list = list[limit-1].ID, list[:limit]
			}
			for i := range list {
				list[i] = list[i].Public()
			}
			protocol.JSON(w, 200, map[string]any{"machines": list, "next_cursor": next})
		case "POST":
			var req api.CreateRequest
			if protocol.Decode(w, r, &req) != nil {
				s.fail(w, 400, "INVALID_REQUEST", request)
				return
			}
			m, e := s.Engine.Create(r.Context(), tenant, r.Header.Get("Idempotency-Key"), req)
			switch {
			case errors.Is(e, rt.ErrInvalidCreate):
				s.fail(w, 400, "INVALID_CREATE_REQUEST", request)
			case errors.Is(e, rt.ErrCreateConflict):
				s.fail(w, 409, "IDEMPOTENCY_CONFLICT", request)
			case errors.Is(e, rt.ErrCapacityExceeded):
				s.fail(w, 409, "CAPACITY_EXCEEDED", request)
			case errors.Is(e, rt.ErrProvisioning):
				protocol.JSON(w, http.StatusConflict, api.Error{
					Code: "PROVISIONING_FAILED", Message: "provisioning failed", RequestID: request, MachineID: m.ID,
				})
			case e != nil:
				s.fail(w, 500, "STORE_ERROR", request)
			default:
				protocol.JSON(w, 201, m.Public())
			}
		default:
			w.Header().Set("Allow", "GET, POST")
			s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
		}
		return
	}
	if !security.ID(parts[2]) {
		s.fail(w, http.StatusNotFound, "NOT_FOUND", request)
		return
	}
	id := parts[2]
	m, e := s.Engine.Store.Get(r.Context(), id, tenant)
	if e != nil {
		if errors.Is(e, machine.ErrNotFound) {
			s.fail(w, 404, "NOT_FOUND", request)
		} else {
			s.fail(w, 500, "STORE_ERROR", request)
		}
		return
	}
	if hosted && m.IdempotencyKey != "hosted-"+m.ID {
		s.fail(w, http.StatusNotFound, "NOT_FOUND", request)
		return
	}
	if len(parts) == 3 {
		switch r.Method {
		case "GET":
			protocol.JSON(w, 200, m.Public())
		case "DELETE":
			m, e = s.Engine.ActionKey(r.Context(), id, tenant, "delete", r.Header.Get("Idempotency-Key"))
			if e != nil {
				s.fail(w, 409, "DELETE_FAILED", request)
				return
			}
			protocol.JSON(w, 200, m.Public())
		default:
			w.Header().Set("Allow", "GET, DELETE")
			s.fail(w, 405, "METHOD_NOT_ALLOWED", request)
		}
		return
	}
	action := parts[3]
	if len(parts) == 4 && action == "disk" && r.Method == http.MethodPatch {
		if m.IdempotencyKey == "hosted-"+m.ID {
			s.fail(w, http.StatusConflict, "USE_HOSTED_DISK_ADMISSION", request)
			return
		}
		var size api.ResizeDiskRequest
		if protocol.Decode(w, r, &size) != nil {
			s.fail(w, http.StatusBadRequest, "INVALID_REQUEST", request)
			return
		}
		updated, err := s.Engine.ResizeDisk(r.Context(), id, tenant, size.DiskGB)
		if err != nil {
			s.fail(w, http.StatusConflict, "DISK_RESIZE_FAILED", request)
			return
		}
		protocol.JSON(w, http.StatusOK, updated.Public())
		return
	}
	if len(parts) == 4 && action == "operations" && r.Method == http.MethodGet {
		history, err := s.Engine.Store.Operations(r.Context(), id, 100)
		if err != nil {
			s.fail(w, http.StatusInternalServerError, "STORE_ERROR", request)
			return
		}
		if m.ActiveOperation != nil {
			active := *m.ActiveOperation
			active.KeyHash = ""
			history = append([]api.Operation{active}, history...)
		}
		protocol.JSON(w, http.StatusOK, map[string]any{"operations": history})
		return
	}
	if action == "backups" {
		s.serveBackups(w, r, m, parts[4:], request)
		return
	}
	if len(parts) == 4 && r.Method == "POST" && (action == "start" || action == "stop" || action == "restart") {
		m, e = s.Engine.ActionKey(r.Context(), id, tenant, action, r.Header.Get("Idempotency-Key"))
		if e != nil {
			s.fail(w, 409, "LIFECYCLE_FAILED", request)
			return
		}
		protocol.JSON(w, 200, m.Public())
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
			var value api.Checkpoint
			e := s.Engine.WithStopped(r.Context(), id, tenant, func(current api.Machine) error {
				var err error
				value, err = s.Checkpoints.Create(r.Context(), current, s.Disk(id))
				return err
			})
			if e != nil {
				s.fail(w, 409, "CHECKPOINT_ERROR", request)
				return
			}
			protocol.JSON(w, 201, value)
			return
		}
		if len(parts) == 6 && parts[5] == "restore" && r.Method == "POST" {
			if e = s.Engine.WithStopped(r.Context(), id, tenant, func(current api.Machine) error {
				return s.Checkpoints.Restore(r.Context(), current, parts[4], s.Disk(id))
			}); e != nil {
				s.fail(w, 409, "RESTORE_FAILED", request)
				return
			}
			protocol.JSON(w, 200, map[string]string{"status": "restored"})
			return
		}
		if len(parts) == 5 && r.Method == http.MethodDelete {
			if !security.ID(parts[4]) {
				s.fail(w, http.StatusBadRequest, "INVALID_REQUEST", request)
				return
			}
			err := s.Engine.WithStopped(r.Context(), id, tenant, func(current api.Machine) error {
				return s.Checkpoints.Delete(current, parts[4])
			})
			if err != nil {
				s.fail(w, http.StatusConflict, "CHECKPOINT_DELETE_FAILED", request)
				return
			}
			protocol.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
			return
		}
	}
	path := ""
	switch {
	case action == "exec" && len(parts) == 4 && r.Method == "POST":
		path = "/exec"
	case action == "executions" && len(parts) == 6 && parts[5] == "stream" && r.Method == "GET":
		path = "/executions/" + url.PathEscape(parts[4]) + "/stream"
	case action == "executions" && len(parts) == 5 && r.Method == "GET":
		path = "/executions/" + url.PathEscape(parts[4])
	case action == "executions" && len(parts) == 6 && parts[5] == "cancel" && r.Method == "POST":
		path = "/executions/" + url.PathEscape(parts[4]) + "/cancel"
	case action == "files" && len(parts) == 4 && (r.Method == "GET" || r.Method == "POST" || r.Method == "DELETE"):
		path = "/files?" + r.URL.RawQuery
	default:
		s.fail(w, http.StatusNotFound, "NOT_FOUND", request)
		return
	}
	g, e := s.Engine.Guest(r.Context(), id, tenant)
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
	if resp.StatusCode >= 400 {
		s.fail(w, resp.StatusCode, guestErrorCode(resp.StatusCode), request)
		return
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if strings.HasSuffix(path, "/stream") {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(resp.StatusCode)
		buffer := make([]byte, 32768)
		for {
			n, readErr := resp.Body.Read(buffer)
			if n > 0 {
				if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
					return
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
			if readErr != nil {
				return
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, io.LimitReader(resp.Body, protocol.MaxBody))
}

func guestErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "INVALID_GUEST_REQUEST"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "GUEST_CONFLICT"
	case http.StatusRequestEntityTooLarge:
		return "REQUEST_TOO_LARGE"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	default:
		return "GUEST_ERROR"
	}
}

func (s *Server) serveBackups(w http.ResponseWriter, r *http.Request, m api.Machine, parts []string, request string) {
	if s.Backups == nil || s.Disk == nil {
		s.fail(w, http.StatusServiceUnavailable, "BACKUPS_UNAVAILABLE", request)
		return
	}
	switch {
	case len(parts) == 0 && r.Method == http.MethodGet:
		backups, err := s.Backups.List(m)
		if err != nil {
			s.fail(w, http.StatusInternalServerError, "BACKUP_ERROR", request)
			return
		}
		protocol.JSON(w, http.StatusOK, map[string]any{"backups": backups})
	case len(parts) == 0 && r.Method == http.MethodPost:
		var backup api.Backup
		err := s.Engine.WithStopped(r.Context(), m.ID, m.Tenant, func(current api.Machine) error {
			var err error
			backup, err = s.Backups.Create(r.Context(), current, s.Disk(current.ID))
			return err
		})
		if err != nil {
			s.fail(w, http.StatusConflict, "BACKUP_ERROR", request)
			return
		}
		protocol.JSON(w, http.StatusCreated, backup)
	case len(parts) == 2 && parts[1] == "restore" && r.Method == http.MethodPost:
		source := r.URL.Query().Get("source_machine")
		if source == "" {
			source = m.ID
		}
		if !security.ID(parts[0]) || !security.ID(source) {
			s.fail(w, http.StatusBadRequest, "INVALID_REQUEST", request)
			return
		}
		err := s.Engine.WithStopped(r.Context(), m.ID, m.Tenant, func(current api.Machine) error {
			return s.Backups.Restore(r.Context(), current, source, parts[0], s.Disk(current.ID))
		})
		if err != nil {
			s.fail(w, http.StatusConflict, "RESTORE_FAILED", request)
			return
		}
		protocol.JSON(w, http.StatusOK, map[string]string{"status": "restored"})
	default:
		s.fail(w, http.StatusNotFound, "NOT_FOUND", request)
	}
}

func (s *Server) Reconcile(ctx context.Context) {
	s.Engine.Reconcile(ctx)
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

type auditResponse struct {
	http.ResponseWriter
	status int
}

func (w *auditResponse) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *auditResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *auditResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
