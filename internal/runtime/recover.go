package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func (e *Engine) RecoverAssigned(ctx context.Context, tenant, id, job, backup string, request api.CreateRequest) (api.Machine, error) {
	if !security.ID(tenant) || !security.ID(id) || !security.ID(job) || !security.ID(backup) {
		return api.Machine{}, errors.New("invalid hosted recovery identity")
	}
	if e.DiskRecovery == nil {
		return api.Machine{}, errors.New("hosted backup recovery is unavailable on this node")
	}
	if err := security.ValidateCreate(request); err != nil {
		return api.Machine{}, err
	}
	sum := sha256.Sum256([]byte(job))
	now := time.Now().UTC()
	op := &api.Operation{ID: job, KeyHash: hex.EncodeToString(sum[:]), Action: "recover",
		BackupID: backup, Status: "RUNNING", CreatedAt: now, UpdatedAt: now}
	m, release, err := e.reserve(ctx, tenant, "hosted-"+id, id, request, op)
	if err != nil {
		return m, err
	}
	if release != nil {
		defer release()
		err := e.resumeOperation(ctx, &m)
		return m, err
	}
	release, err = e.machines.Lock(ctx, id)
	if err != nil {
		return m, err
	}
	defer release()
	m, err = e.Store.Get(ctx, id, tenant)
	if err != nil {
		return m, err
	}
	existing, err := e.Store.Operation(ctx, id, op.KeyHash)
	if err == nil {
		if existing.Action != "recover" || existing.BackupID != backup {
			return m, ErrOperationConflict
		}
		if existing.Status == "FAILED" {
			return m, ErrOperationFailed
		}
		return m, nil
	}
	if !errors.Is(err, machine.ErrOperationNotFound) {
		return m, err
	}
	if m.ActiveOperation == nil {
		// A previous recovery may have failed before it could start the guest.
		if m.State != api.Stopped && m.State != api.Failed {
			return m, ErrOperationConflict
		}
		if m.State == api.Failed {
			if err := e.perform(ctx, &m, "stop"); err != nil {
				return m, err
			}
		}
		m.ActiveOperation = op
		if err := e.save(ctx, &m); err != nil {
			return m, err
		}
	} else if m.ActiveOperation.KeyHash != op.KeyHash || m.ActiveOperation.BackupID != backup {
		return m, ErrOperationConflict
	}
	err = e.resumeOperation(ctx, &m)
	return m, err
}
