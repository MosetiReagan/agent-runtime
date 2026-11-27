package controlplane

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/pkg/protocol"
	"net/http"
	"strings"
)

type Server struct {
	DB          Postgres
	AdminDigest string
}

func (s Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, _ := security.RandomID()
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/v1/health" && r.Method == "GET" {
		protocol.JSON(w, 200, map[string]string{"status": "process-alive", "database_readiness": "not-checked"})
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(token) < 32 || len(token) > 256 {
		http.Error(w, "unauthorized", 401)
		return
	}
	sum := sha256.Sum256([]byte(token))
	digest := hex.EncodeToString(sum[:])
	admin := len(s.AdminDigest) == 64 && subtle.ConstantTimeCompare([]byte(s.AdminDigest), []byte(digest)) == 1
	if strings.HasPrefix(r.URL.Path, "/admin/") {
		if !admin {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.URL.Path == "/admin/organizations" && r.Method == "POST" {
			var req struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if protocol.Decode(w, r, &req) != nil {
				http.Error(w, "invalid request", 400)
				return
			}
			data, e := s.DB.CreateOrganization(r.Context(), req.ID, req.Name)
			if e != nil {
				http.Error(w, "organization creation failed", 409)
				return
			}
			protocol.JSON(w, 201, data)
			return
		}
		http.Error(w, "admin operation not implemented", 501)
		return
	}
	tenant, e := s.DB.Authenticate(r.Context(), digest)
	if e != nil {
		http.Error(w, "unauthorized", 401)
		return
	}
	var data json.RawMessage
	switch {
	case r.URL.Path == "/v1/machines" && r.Method == "GET":
		data, e = s.DB.Machines(r.Context(), tenant)
	case r.URL.Path == "/v1/nodes" && r.Method == "GET":
		http.Error(w, "node inventory restricted to administrators", 403)
		return
	default:
		http.Error(w, "hosted route not implemented", 501)
		return
	}
	if e != nil {
		http.Error(w, "database unavailable", 503)
		return
	}
	protocol.JSON(w, 200, data)
}
