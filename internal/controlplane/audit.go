package controlplane

import (
	"net/http"

	"github.com/MosetiReagan/runstead/internal/security"
)

// Administrative attempts are durably recorded before a mutation. Avoid
// storing request bodies, query parameters, or authentication material.
func (s Server) recordAdministration(w http.ResponseWriter, r *http.Request, tenant, actor string, parts []string) bool {
	if len(parts) < 2 || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodDelete) {
		return true
	}
	action := parts[1]
	resource := ""
	if parts[0] == "v1" && len(parts) > 2 {
		action = parts[2]
		if len(parts) > 3 && security.ID(parts[3]) {
			resource = parts[3]
		}
	} else if len(parts) > 2 && security.ID(parts[2]) {
		resource = parts[2]
	}
	switch action {
	case "users", "organizations", "nodes", "machines", "images", "members", "keys":
	default:
		return true
	}
	_, err := s.DB.Query(r.Context(), `WITH recorded AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id,details)
 VALUES(NULLIF(:'tenant',''),:'actor',:'action',NULLIF(:'resource',''),:'request',
 jsonb_build_object('stage','requested','method',:'method'::text)) RETURNING sequence
 ) SELECT to_json(sequence) FROM recorded;`, map[string]string{
		"tenant": tenant, "actor": actor, "action": action, "resource": resource,
		"request": w.Header().Get("X-Request-ID"), "method": r.Method,
	})
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
	}
	return err == nil
}
