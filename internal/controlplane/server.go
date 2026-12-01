package controlplane

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MosetiReagan/runstead/internal/observability"
	"github.com/MosetiReagan/runstead/internal/relay"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
	"github.com/jackc/pgx/v5/pgconn"
)

type Server struct {
	DB            Postgres
	AdminDigest   string
	Relay         *Relay
	Images        *Images
	Metrics       *observability.Metrics
	Admission     *Admission
	Capacity      CapacityConfig
	initialize    sync.Once
	initErr       error
	nodeAdmission nodeAdmission
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.initialize.Do(func() {
		if s.Admission == nil {
			s.Admission, s.initErr = NewAdmissionWithCapacity(nil, &s.Capacity)
		}
	})
	if s.initErr != nil {
		fail(w, http.StatusServiceUnavailable, "ADMISSION_UNAVAILABLE")
		return
	}
	request, _ := security.RandomID()
	w.Header().Set("X-Request-ID", request)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/v1/health" {
		if r.Method == http.MethodGet {
			protocol.JSON(w, http.StatusOK, map[string]string{"status": "process-alive"})
		} else {
			w.Header().Set("Allow", "GET")
			fail(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
		}
		return
	}
	if r.Method == http.MethodGet && serveAdminUI(w, r.URL.Path) {
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(token) > 256 {
		fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}
	sum := sha256.Sum256([]byte(token))
	digest := hex.EncodeToString(sum[:])
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	class := tenantTraffic
	if relay.Machine(r.Method, r.URL) != "" {
		class = relayTraffic
	}
	if strings.HasPrefix(r.URL.Path, "/internal/") {
		if len(parts) < 4 || parts[1] != "v1" || parts[2] != "nodes" || !s.nodeAdmission.eligible(parts[3], digest) {
			fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
			return
		}
		class = nodeTraffic
	} else if strings.HasPrefix(r.URL.Path, "/admin/") || r.URL.Path == "/metrics" || r.URL.Path == "/v1/readiness" {
		if len(s.AdminDigest) != 64 || subtle.ConstantTimeCompare([]byte(s.AdminDigest), []byte(digest)) != 1 {
			fail(w, http.StatusForbidden, "FORBIDDEN")
			return
		}
		class = adminTraffic
	}
	release, status := s.Admission.enter(r, class)
	if status != 0 {
		w.Header().Set("Retry-After", "1")
		fail(w, status, "ADMISSION_LIMITED")
		return
	}
	defer release()
	r = r.WithContext(context.WithValue(r.Context(), databaseClassKey{}, class))
	if parts[0] == "admin" || r.URL.Path == "/metrics" || r.URL.Path == "/v1/readiness" {

		if len(s.AdminDigest) != 64 || subtle.ConstantTimeCompare([]byte(s.AdminDigest), []byte(digest)) != 1 {
			fail(w, http.StatusForbidden, "FORBIDDEN")
			return
		}
		switch {
		case r.URL.Path == "/metrics" && r.Method == http.MethodGet && s.Metrics != nil:
			s.Metrics.ServeHTTP(w, r)
			s.Admission.writeMetrics(w)
			s.DB.writeMetrics(w)
		case r.URL.Path == "/v1/readiness" && r.Method == http.MethodGet:
			if !s.DB.Ready(r.Context()) {
				fail(w, http.StatusServiceUnavailable, "SCHEMA_UNAVAILABLE")
				return
			}
			protocol.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
		default:
			if s.recordAdministration(w, r, "", "administrator", parts) {
				s.admin(w, r, parts[1:])
			}
		}
		return
	}
	if parts[0] == "internal" {
		s.node(w, r, parts[1:], digest)
		return
	}
	actor, err := s.DB.principal(r.Context(), digest)
	if errors.Is(err, errUnauthorized) {
		fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE")
		return
	}
	s.tenant(w, r, parts, actor)
}

func fail(w http.ResponseWriter, status int, code string) {
	protocol.JSON(w, status, api.Error{
		Code: code, Message: strings.ReplaceAll(strings.ToLower(code), "_", " "), RequestID: w.Header().Get("X-Request-ID"),
	})
}

func output(w http.ResponseWriter, result json.RawMessage, err error, status int) {
	if err != nil {
		databaseFailure(w, err)
	} else if string(result) == "null" {
		fail(w, http.StatusNotFound, "NOT_FOUND")
	} else {
		protocol.JSON(w, status, result)
	}
}

func databaseFailure(w http.ResponseWriter, err error) {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		switch databaseError.Code {
		case "23505", "23503", "40001", "40P01":
			fail(w, http.StatusConflict, "DATABASE_CONFLICT")
			return
		case "23514", "23502", "22001", "22003", "22007", "22P02":
			fail(w, http.StatusBadRequest, "INVALID_DATABASE_INPUT")
			return
		case "57014":
			fail(w, http.StatusGatewayTimeout, "DATABASE_TIMEOUT")
			return
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		fail(w, http.StatusGatewayTimeout, "DATABASE_TIMEOUT")
		return
	}
	fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
}

func validDigest(value string) bool {
	digest, err := hex.DecodeString(value)
	return err == nil && len(digest) == sha256.Size
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request, parts []string) {
	ctx := r.Context()
	switch {
	case len(parts) == 3 && parts[0] == "machines" && security.ID(parts[1]) && parts[2] == "recover" && r.Method == http.MethodPost:
		s.recoverMachine(w, r, parts[1])
	case len(parts) == 1 && parts[0] == "images" && r.Method == http.MethodPost:
		s.publishImage(w, r)
	case len(parts) >= 1 && parts[0] == "users":
		s.adminUsers(w, r, parts)
	case len(parts) == 3 && parts[0] == "organizations" && security.ID(parts[1]) && parts[2] == "tariffs" && r.Method == http.MethodPost:
		s.setTariff(w, r, parts[1])
	case len(parts) == 1 && parts[0] == "organizations" && r.Method == http.MethodGet:
		data, err := s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(o) ORDER BY o.id),'[]'::jsonb)
 FROM (SELECT id,name,created_at FROM organizations ORDER BY id LIMIT 500) o;`, nil)
		output(w, data, err, http.StatusOK)
	case len(parts) == 1 && parts[0] == "nodes" && r.Method == http.MethodGet:
		list, err := s.DB.Nodes(ctx)
		output(w, list, err, http.StatusOK)
	case len(parts) == 3 && parts[0] == "nodes" && security.ID(parts[1]) && parts[2] == "credentials" && r.Method == http.MethodPost:
		var req struct {
			Previous string `json:"previous_sha256"`
			SHA256   string `json:"sha256"`
		}
		if protocol.Decode(w, r, &req) != nil || !validDigest(req.Previous) || !validDigest(req.SHA256) || strings.EqualFold(req.Previous, req.SHA256) {
			fail(w, http.StatusBadRequest, "INVALID_NODE_CREDENTIAL")
			return
		}
		result, err := s.DB.Query(ctx, `WITH rotated AS (
 UPDATE nodes n SET token_sha256=@digest,token_reference='sha256'
 WHERE n.id=@id AND n.token_sha256=@previous
 AND NOT EXISTS(SELECT 1 FROM hosted_recoveries h WHERE h.source_node=n.id)
 RETURNING id,enabled,endpoint,total_cpu,total_memory_mb,total_disk_gb
 ) SELECT to_jsonb(rotated) FROM rotated;`, map[string]string{"id": parts[1], "previous": strings.ToLower(req.Previous), "digest": strings.ToLower(req.SHA256)})
		if err == nil && string(result) == "null" {
			fail(w, http.StatusConflict, "NODE_CREDENTIAL_CONFLICT")
			return
		}
		if err == nil {
			var node struct{ Enabled bool }
			_ = json.Unmarshal(result, &node)
			s.nodeAdmission.update(parts[1], strings.ToLower(req.SHA256), node.Enabled)
		}
		output(w, result, err, http.StatusOK)
	case len(parts) == 1 && parts[0] == "nodes" && r.Method == http.MethodPost:
		var req enrollment
		if protocol.Decode(w, r, &req) != nil || !security.ID(req.ID) || !validDigest(req.SHA256) || req.CPU < 1 ||
			req.CPU > math.MaxInt32 || req.MemoryMB < 128 || (req.Disk != nil && *req.Disk < 1) {
			fail(w, http.StatusBadRequest, "INVALID_NODE")
			return
		}
		req.SHA256 = strings.ToLower(req.SHA256)
		if req.Endpoint != "" {
			endpoint, err := relay.HTTPSOrigin(req.Endpoint)
			if err != nil {
				fail(w, http.StatusBadRequest, "INVALID_NODE_ENDPOINT")
				return
			}
			req.Endpoint = endpoint.String()
		}
		result, err := s.DB.Enroll(ctx, req)
		if err == nil && string(result) == "null" {
			fail(w, http.StatusConflict, "NODE_ENROLLMENT_CONFLICT")
			return
		}
		if err == nil {
			s.nodeAdmission.update(req.ID, req.SHA256, true)
		}
		output(w, result, err, http.StatusCreated)
	case len(parts) == 2 && parts[0] == "nodes" && security.ID(parts[1]) && r.Method == http.MethodDelete:
		result, err := s.DB.DisableNode(ctx, parts[1])
		if err == nil {
			s.nodeAdmission.update(parts[1], "", false)
		}
		output(w, result, err, http.StatusOK)
	case len(parts) == 1 && parts[0] == "organizations" && r.Method == http.MethodPost:
		var req organization
		if protocol.Decode(w, r, &req) != nil || !security.ID(req.ID) || len(strings.TrimSpace(req.Name)) == 0 || len(req.Name) > 256 {
			fail(w, http.StatusBadRequest, "INVALID_ORGANIZATION")
			return
		}
		result, err := s.DB.CreateOrganization(ctx, req)
		output(w, result, err, http.StatusCreated)
	case len(parts) == 3 && parts[0] == "organizations" && security.ID(parts[1]) && parts[2] == "quota" && r.Method == http.MethodPut:
		var req quota
		if protocol.Decode(w, r, &req) != nil || req.CPU < 0 || req.CPU > math.MaxInt32 || req.MemoryMB < 0 ||
			req.Machines < 0 || req.Machines > math.MaxInt32 || (req.Disk != nil && *req.Disk < 0) {
			fail(w, http.StatusBadRequest, "INVALID_QUOTA")
			return
		}
		result, err := s.DB.SetQuota(ctx, parts[1], req)
		output(w, result, err, http.StatusOK)
	case len(parts) == 3 && parts[0] == "organizations" && security.ID(parts[1]) && parts[2] == "keys" && r.Method == http.MethodPost:
		var req tenantKey
		if protocol.Decode(w, r, &req) != nil || !security.ID(req.ID) || req.UserID != "" || !validDigest(req.SHA256) || !req.ExpiresAt.After(time.Now()) {
			fail(w, http.StatusBadRequest, "INVALID_TENANT_KEY")
			return
		}
		req.SHA256 = strings.ToLower(req.SHA256)
		result, err := s.DB.RegisterKey(ctx, parts[1], req)
		output(w, result, err, http.StatusCreated)
	case len(parts) == 4 && parts[0] == "organizations" && security.ID(parts[1]) && parts[2] == "keys" &&
		security.ID(parts[3]) && r.Method == http.MethodDelete:
		result, err := s.DB.RevokeKey(ctx, parts[1], parts[3])
		output(w, result, err, http.StatusOK)
	default:
		fail(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (s *Server) tenant(w http.ResponseWriter, r *http.Request, parts []string, actor principal) {
	ctx := r.Context()
	tenant := actor.Tenant
	if allowed := api.RejectMethod(r.Method, r.URL.Path); allowed != "" {
		w.Header().Set("Allow", allowed)
		fail(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
		return
	}
	switch {
	case r.URL.Path == "/v1/version" && r.Method == http.MethodGet:
		protocol.JSON(w, http.StatusOK, api.BuildIdentity())
		return
	case r.URL.Path == "/v1/nodes" && r.Method == http.MethodGet:
		data, err := s.DB.TenantNodes(ctx, tenant)
		output(w, data, err, http.StatusOK)
		return
	}
	if len(parts) >= 2 && parts[0] == "v1" {
		switch {
		case parts[1] == "images":
			s.imageRoutes(w, r, parts, tenant)
			return
		case parts[1] == "organization":
			// Only an owner can mutate organization membership or keys.
			if actor.Role != "owner" || s.recordAdministration(w, r, tenant, actor.KeyID, parts) {
				s.manageOrganization(w, r, parts, actor)
			}
			return
		case len(parts) == 2 && parts[1] == "usage" && r.Method == http.MethodGet:
			s.organizationUsage(w, r, actor)
			return
		}
	}
	if machine := relay.Machine(r.Method, r.URL); machine != "" {
		s.relayGuest(w, r, tenant, machine)
		return
	}
	if len(parts) < 2 || parts[0] != "v1" || parts[1] != "machines" {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	if len(parts) == 2 && r.Method == http.MethodGet {
		after, limit, err := security.MachinePage(r.URL.RawQuery)
		if err != nil {
			fail(w, http.StatusBadRequest, "INVALID_PAGINATION")
			return
		}
		value, err := s.DB.Machines(ctx, tenant, after, limit)
		output(w, value, err, http.StatusOK)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key != "" && !security.ValidIdempotencyKey(key) {
		fail(w, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY")
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost {
		var req api.CreateRequest
		if key == "" || protocol.Decode(w, r, &req) != nil || security.ValidateCreate(req) != nil {
			fail(w, http.StatusBadRequest, "INVALID_CREATE_REQUEST")
			return
		}
		machine, err := security.RandomID()
		if err != nil {
			fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
			return
		}
		job, err := security.RandomID()
		if err != nil {
			fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
			return
		}
		result, err := s.DB.Reserve(ctx, tenant, machine, job, key, req)
		writePlacement(w, result, err)
		return
	}
	if len(parts) < 3 || !security.ID(parts[2]) {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	id := parts[2]
	if len(parts) == 3 && r.Method == http.MethodGet {
		value, err := s.DB.Machine(ctx, tenant, id)
		output(w, value, err, http.StatusOK)
		return
	}
	if len(parts) == 4 && parts[3] == "operations" && r.Method == http.MethodGet {
		value, err := s.DB.Query(ctx, `SELECT jsonb_build_object('operations',COALESCE((
 SELECT jsonb_agg(to_jsonb(history) ORDER BY history.created_at DESC) FROM (
   SELECT j.id,j.action,j.created_at,COALESCE(j.completed_at,j.created_at) AS updated_at,
     CASE j.state WHEN 'LEASED' THEN 'RUNNING' WHEN 'DONE' THEN 'SUCCEEDED' ELSE j.state END AS status
   FROM hosted_jobs j WHERE j.machine_id=m.id ORDER BY j.created_at DESC,j.id DESC LIMIT 100
 ) history
 ),'[]'::jsonb)) FROM machines m WHERE m.id=@id AND m.organization_id=@tenant;`,
			map[string]string{"id": id, "tenant": tenant})
		output(w, value, err, http.StatusOK)
		return
	}

	if len(parts) == 4 && parts[3] == "disk" && r.Method == http.MethodPatch {
		s.resizeDisk(w, r, tenant, id, key)
		return
	}

	action := ""
	switch {
	case len(parts) == 3 && r.Method == http.MethodDelete:
		action = "delete"
	case len(parts) == 4 && r.Method == http.MethodPost && (parts[3] == "start" || parts[3] == "stop" || parts[3] == "restart"):
		action = parts[3]
	}
	if action == "" {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	job, err := security.RandomID()
	if err != nil {
		fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
		return
	}
	result, err := s.DB.Enqueue(ctx, tenant, id, job, action, key)
	writePlacement(w, result, err)
}

func writePlacement(w http.ResponseWriter, result placement, err error) {
	if err != nil {
		databaseFailure(w, err)
		return
	}
	switch result.Result {
	case "queued":
		protocol.JSON(w, http.StatusAccepted, result.Machine)
	case "existing":
		protocol.JSON(w, http.StatusOK, result.Machine)
	case "missing":
		fail(w, http.StatusNotFound, "NOT_FOUND")
	case "quota":
		fail(w, http.StatusConflict, "TENANT_QUOTA")
	case "capacity":
		fail(w, http.StatusServiceUnavailable, "NODE_CAPACITY")
	case "conflict":
		fail(w, http.StatusConflict, "OPERATION_CONFLICT")
	default:
		fail(w, http.StatusInternalServerError, "INVALID_PLACEMENT")
	}
}

func (s *Server) node(w http.ResponseWriter, r *http.Request, parts []string, digest string) {
	if r.Method == http.MethodGet && (len(parts) == 5 || (len(parts) == 6 && parts[5] == "data")) &&
		parts[0] == "v1" && parts[1] == "nodes" && security.ID(parts[2]) && parts[3] == "images" && security.ID(parts[4]) {
		s.nodeImage(w, r, parts[2], digest, parts[4], len(parts) == 6)
		return
	}
	if r.Method != http.MethodPost || len(parts) < 4 || parts[0] != "v1" || parts[1] != "nodes" || !security.ID(parts[2]) {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	ctx, id := r.Context(), parts[2]
	switch {
	case len(parts) == 4 && parts[3] == "observations":
		var observations []Observation
		if protocol.Decode(w, r, &observations) != nil || !validObservations(observations) {
			fail(w, http.StatusBadRequest, "INVALID_NODE_OBSERVATIONS")
			return
		}
		ok, err := s.DB.Observe(ctx, id, digest, observations)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
		} else if !ok {
			fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	case len(parts) == 4 && parts[3] == "heartbeat":
		authorized, err := s.DB.Heartbeat(ctx, id, digest)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
		} else if !authorized {
			fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	case len(parts) == 5 && parts[3] == "jobs" && parts[4] == "claim":
		lease, err := security.RandomID()
		if err != nil {
			fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
			return
		}
		job, err := s.DB.Claim(ctx, id, digest, lease)
		switch {
		case errors.Is(err, errUnauthorized):
			fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		case err != nil:
			fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
		case job == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			protocol.JSON(w, http.StatusOK, job)
		}
	case len(parts) == 6 && parts[3] == "jobs" && security.ID(parts[4]) && parts[5] == "complete":
		var result JobResult
		if protocol.Decode(w, r, &result) != nil || !security.ID(result.Lease) || result.Generation > math.MaxInt64 || result.DiskConfirmedGB < 0 || result.DiskConfirmedGB > 1024 ||
			(result.State != api.Running && result.State != api.Stopped && result.State != api.Destroyed && result.State != api.Failed) {
			fail(w, http.StatusBadRequest, "INVALID_NODE_RESULT")
			return
		}
		status, err := s.DB.Complete(ctx, id, digest, parts[4], result)
		switch {
		case err != nil:
			fail(w, http.StatusServiceUnavailable, "DATABASE_OPERATION_FAILED")
		case status == "recorded":
			w.WriteHeader(http.StatusNoContent)
		case status == "unauthorized":
			fail(w, http.StatusUnauthorized, "UNAUTHORIZED")
		case status == "stale":
			fail(w, http.StatusConflict, "STALE_LEASE")
		default:
			fail(w, http.StatusBadRequest, "INVALID_NODE_RESULT")
		}
	default:
		fail(w, http.StatusNotFound, "NOT_FOUND")
	}
}
