package controlplane

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

func (s Server) resizeDisk(w http.ResponseWriter, r *http.Request, tenant, id, key string) {
	var request api.ResizeDiskRequest
	if protocol.Decode(w, r, &request) != nil || request.DiskGB < 1 || request.DiskGB > 1024 {
		fail(w, http.StatusBadRequest, "INVALID_DISK_ALLOCATION")
		return
	}
	job, err := security.RandomID()
	if err != nil {
		fail(w, http.StatusInternalServerError, "ID_ALLOCATION_FAILED")
		return
	}
	raw, err := s.DB.Query(r.Context(), `SELECT hosted_resize(:'tenant',:'machine',:'job',:'key',:'disk'::bigint);`,
		map[string]string{"tenant": tenant, "machine": id, "job": job, "key": key, "disk": strconv.Itoa(request.DiskGB)})
	var result placement
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	writePlacement(w, result, err)
}
