package controlplane

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

func (s Server) recoverMachine(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		Source      string `json:"source_node"`
		Destination string `json:"target_node"`
		Backup      string `json:"backup_id"`
		Fence       string `json:"fencing_reference"`
		Fenced      bool   `json:"source_fenced"`
	}
	key := r.Header.Get("Idempotency-Key")
	if protocol.Decode(w, r, &request) != nil || !security.ID(request.Source) || !security.ID(request.Destination) ||
		!security.ID(request.Backup) || !request.Fenced || len(strings.TrimSpace(request.Fence)) < 8 ||
		len(request.Fence) > 256 || key == "" || len(key) > 128 {
		fail(w, http.StatusBadRequest, "INVALID_RECOVERY_REQUEST")
		return
	}
	job, err := security.RandomID()
	if err != nil {
		fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
		return
	}
	raw, err := s.DB.Query(r.Context(), `SELECT hosted_recover(:'machine',:'job',:'key',:'source',:'target',:'archive',:'fence');`,
		map[string]string{"machine": id, "job": job, "key": key, "source": request.Source, "target": request.Destination,
			"archive": request.Backup, "fence": request.Fence})
	var result placement
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	if err == nil && result.Result == "fencing" {
		fail(w, http.StatusConflict, "SOURCE_REQUIRES_FENCING")
		return
	}
	writePlacement(w, result, err)
}
