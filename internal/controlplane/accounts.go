package controlplane

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type principal struct {
	Tenant string `json:"tenant"`
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	KeyID  string `json:"key_id"`
}

func (p Postgres) principal(ctx context.Context, digest string) (principal, error) {
	raw, err := p.Query(ctx, `SELECT jsonb_build_object('tenant', k.organization_id, 'user_id', COALESCE(k.user_id,''),
 'role', CASE WHEN k.user_id IS NULL THEN 'owner' ELSE m.role END, 'key_id', k.id)
 FROM api_keys k LEFT JOIN memberships m ON m.organization_id=k.organization_id AND m.user_id=k.user_id
 LEFT JOIN users u ON u.id=k.user_id
 WHERE k.sha256=:'digest' AND k.revoked_at IS NULL AND k.expires_at>clock_timestamp()
 AND (k.user_id IS NULL OR (u.disabled_at IS NULL AND m.role IS NOT NULL));`, map[string]string{"digest": digest})
	if err != nil {
		return principal{}, err
	}
	var actor principal
	if err := json.Unmarshal(raw, &actor); err != nil {
		return principal{}, err
	}
	if !security.ID(actor.Tenant) || !validRole(actor.Role) {
		return principal{}, errUnauthorized
	}
	return actor, nil
}

func validRole(role string) bool { return role == "owner" || role == "admin" || role == "member" }

func (s Server) adminUsers(w http.ResponseWriter, r *http.Request, parts []string) {
	ctx := r.Context()
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		result, err := s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(u) ORDER BY u.id),'[]'::jsonb)
 FROM (SELECT id,subject,created_at,disabled_at FROM users ORDER BY id LIMIT 500) u;`, nil)
		output(w, result, err, http.StatusOK)
	case len(parts) == 1 && r.Method == http.MethodPost:
		var newUser struct {
			ID      string `json:"id"`
			Subject string `json:"subject"`
		}
		if protocol.Decode(w, r, &newUser) != nil || !security.ID(newUser.ID) || len(newUser.Subject) == 0 || len(newUser.Subject) > 256 {
			fail(w, http.StatusBadRequest, "INVALID_USER")
			return
		}
		result, err := s.DB.Query(ctx, `WITH created AS (
 INSERT INTO users(id,subject) VALUES(:'id',:'subject') ON CONFLICT DO NOTHING RETURNING id,subject,created_at
 ), audit AS (
 INSERT INTO audit_events(actor_id,action,resource_id,request_id)
 SELECT 'admin','user-create',id,:'request' FROM created
 ) SELECT to_jsonb(created) FROM created;`,
			map[string]string{"id": newUser.ID, "subject": newUser.Subject, "request": w.Header().Get("X-Request-ID")})
		if err == nil && string(result) == "null" {
			fail(w, http.StatusConflict, "USER_EXISTS")
			return
		}
		output(w, result, err, http.StatusCreated)
	case len(parts) == 2 && security.ID(parts[1]) && r.Method == http.MethodDelete:
		result, err := s.DB.Query(ctx, `WITH changed AS (
 UPDATE users SET disabled_at=COALESCE(disabled_at,clock_timestamp()) WHERE id=:'id' RETURNING id,disabled_at
 ), audit AS (
 INSERT INTO audit_events(actor_id,action,resource_id,request_id)
 SELECT 'admin','user-disable',id,:'request' FROM changed
 ) SELECT to_jsonb(changed) FROM changed;`, map[string]string{"id": parts[1], "request": w.Header().Get("X-Request-ID")})
		output(w, result, err, http.StatusOK)
	default:
		fail(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (s Server) manageOrganization(w http.ResponseWriter, r *http.Request, parts []string, actor principal) {
	ctx := r.Context()
	if len(parts) == 2 && r.Method == http.MethodGet {
		result, err := s.DB.Query(ctx, `SELECT jsonb_build_object('id',id,'name',name,'role',:'role') FROM organizations WHERE id=:'tenant';`,
			map[string]string{"tenant": actor.Tenant, "role": actor.Role})
		output(w, result, err, http.StatusOK)
		return
	}
	if actor.Role == "member" {
		fail(w, http.StatusForbidden, "FORBIDDEN")
		return
	}
	base := map[string]string{"tenant": actor.Tenant, "actor": actor.KeyID, "request": w.Header().Get("X-Request-ID")}
	switch {
	case len(parts) == 3 && parts[2] == "members" && r.Method == http.MethodGet:
		result, err := s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('user_id',m.user_id,'role',m.role,
 'disabled',u.disabled_at IS NOT NULL) ORDER BY m.user_id),'[]'::jsonb)
 FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.organization_id=:'tenant';`, base)
		output(w, result, err, http.StatusOK)
	case len(parts) == 3 && parts[2] == "keys" && actor.Role == "owner" && r.Method == http.MethodGet:
		result, err := s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(k) ORDER BY k.id),'[]'::jsonb)
 FROM (SELECT id,user_id,expires_at,revoked_at,created_at FROM api_keys WHERE organization_id=:'tenant') k;`, base)
		output(w, result, err, http.StatusOK)
	case actor.Role != "owner":
		fail(w, http.StatusForbidden, "FORBIDDEN")
	case len(parts) == 4 && parts[2] == "members" && security.ID(parts[3]) && (r.Method == http.MethodPut || r.Method == http.MethodDelete):
		user := parts[3]
		if user == actor.UserID {
			fail(w, http.StatusConflict, "CANNOT_CHANGE_OWN_ROLE")
			return
		}
		base["user"] = user
		sql := `DELETE FROM memberships WHERE organization_id=:'tenant' AND user_id=:'user' RETURNING user_id, role`
		action := "member-remove"
		if r.Method == http.MethodPut {
			var value struct {
				Role string `json:"role"`
			}
			if protocol.Decode(w, r, &value) != nil || !validRole(value.Role) {
				fail(w, http.StatusBadRequest, "INVALID_ROLE")
				return
			}
			base["role"] = value.Role
			action = "member-set"
			sql = `INSERT INTO memberships(organization_id,user_id,role)
 SELECT :'tenant',id,:'role' FROM users WHERE id=:'user' AND disabled_at IS NULL
 ON CONFLICT(organization_id,user_id) DO UPDATE SET role=EXCLUDED.role RETURNING user_id,role`
		}
		base["action"] = action
		result, err := s.DB.Query(ctx, "WITH changed AS ("+sql+`), audit AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id)
 SELECT :'tenant',:'actor',:'action',user_id,:'request' FROM changed
 ) SELECT to_jsonb(changed) FROM changed;`, base)
		output(w, result, err, http.StatusOK)
	case len(parts) == 3 && parts[2] == "keys" && r.Method == http.MethodPost:
		var key tenantKey
		if protocol.Decode(w, r, &key) != nil || !security.ID(key.ID) || !security.ID(key.UserID) ||
			!validDigest(key.SHA256) || !key.ExpiresAt.After(time.Now()) {
			fail(w, http.StatusBadRequest, "INVALID_TENANT_KEY")
			return
		}
		value, err := s.DB.registerMemberKey(ctx, base, key)
		output(w, value, err, http.StatusCreated)
	case len(parts) == 4 && parts[2] == "keys" && security.ID(parts[3]) && r.Method == http.MethodDelete:
		base["id"] = parts[3]
		result, err := s.DB.Query(ctx, `WITH changed AS (
 UPDATE api_keys SET revoked_at=COALESCE(revoked_at,clock_timestamp())
 WHERE organization_id=:'tenant' AND id=:'id' RETURNING id,revoked_at
 ), audit AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id)
 SELECT :'tenant',:'actor','key-revoke',id,:'request' FROM changed
 ) SELECT to_jsonb(changed) FROM changed;`, base)
		output(w, result, err, http.StatusOK)
	default:
		fail(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (p Postgres) registerMemberKey(ctx context.Context, vars map[string]string, key tenantKey) (json.RawMessage, error) {
	vars["id"], vars["user"], vars["digest"], vars["expiry"] = key.ID, key.UserID, strings.ToLower(key.SHA256), key.ExpiresAt.UTC().Format(time.RFC3339)
	return p.Query(ctx, `WITH created AS (
 INSERT INTO api_keys(id,organization_id,user_id,sha256,expires_at)
 SELECT :'id',m.organization_id,m.user_id,:'digest',:'expiry'::timestamptz
 FROM memberships m JOIN users u ON u.id=m.user_id
 WHERE m.organization_id=:'tenant' AND m.user_id=:'user' AND u.disabled_at IS NULL
 RETURNING id,user_id,organization_id,expires_at
 ), audit AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id)
 SELECT organization_id,:'actor','key-create',id,:'request' FROM created
 ) SELECT to_jsonb(created) FROM created;`, vars)
}
