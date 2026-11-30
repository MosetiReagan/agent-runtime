package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

var (
	ErrOperationConflict = errors.New("another operation already owns this idempotency key or machine")
	ErrOperationFailed   = errors.New("previous operation failed")
)

func (e *Engine) Action(ctx context.Context, id, tenant, action string) (api.Machine, error) {
	return e.ActionKey(ctx, id, tenant, action, "")
}

func (e *Engine) ActionKey(ctx context.Context, id, tenant, action, key string) (api.Machine, error) {
	if !security.ID(id) || !security.ID(tenant) {
		return api.Machine{}, machine.ErrNotFound
	}
	switch action {
	case "start", "stop", "restart", "delete":
	default:
		return api.Machine{}, errors.New("invalid lifecycle operation")
	}
	if key != "" && !security.ValidIdempotencyKey(key) {
		return api.Machine{}, errors.New("invalid lifecycle operation")
	}
	if key == "" {
		var err error
		key, err = security.RandomID()
		if err != nil {
			return api.Machine{}, err
		}
	}
	hash := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(hash[:])
	unlock, err := e.machines.Lock(ctx, id)
	if err != nil {
		return api.Machine{}, err
	}
	defer unlock()
	m, err := e.Store.Get(ctx, id, tenant)
	if err != nil {
		return m, err
	}
	previous, err := e.Store.Operation(ctx, id, keyHash)
	if err == nil {
		if previous.Action != action {
			return m, ErrOperationConflict
		}
		if previous.Status == "FAILED" {
			return m, ErrOperationFailed
		}
		return m, nil
	}
	if !errors.Is(err, machine.ErrOperationNotFound) {
		return m, err
	}
	if m.ActiveOperation != nil && m.ActiveOperation.KeyHash != keyHash {
		// An operation may have been published before the active pointer was
		// cleared. Resolve that state without applying the operation again.
		if _, err := e.Store.Operation(ctx, id, m.ActiveOperation.KeyHash); err == nil {
			m.ActiveOperation = nil
		} else if errors.Is(err, machine.ErrOperationNotFound) {
			return m, ErrOperationConflict
		} else {
			return m, err
		}
	}
	if m.ActiveOperation != nil && m.ActiveOperation.Action != action {
		return m, ErrOperationConflict
	}
	if m.ActiveOperation == nil {
		opID, err := security.RandomID()
		if err != nil {
			return m, err
		}
		now := time.Now().UTC()
		m.ActiveOperation = &api.Operation{ID: opID, KeyHash: keyHash, Action: action, Status: "RUNNING", CreatedAt: now, UpdatedAt: now}
		if err := e.save(ctx, &m); err != nil {
			return m, err
		}
	}
	err = e.resumeOperation(ctx, &m)
	return m, err
}

func (e *Engine) resumeOperation(ctx context.Context, m *api.Machine) error {
	op := *m.ActiveOperation
	existing, err := e.Store.Operation(ctx, m.ID, op.KeyHash)
	if err == nil {
		m.ActiveOperation = nil
		if err := e.save(ctx, m); err != nil {
			return err
		}
		if existing.Status == "FAILED" {
			return ErrOperationFailed
		}
		return nil
	}
	if !errors.Is(err, machine.ErrOperationNotFound) {
		return err
	}

	action := op.Action
	if action == "recover" {
		if op.Phase != "starting" {
			if m.State == api.Creating {
				if err := e.transition(ctx, m, api.Stopped); err != nil {
					return err
				}
			}
			if m.State != api.Stopped || e.DiskRecovery == nil {
				return e.operationError(ctx, m, op, errLifecycle)
			}
			if err := e.DiskRecovery(ctx, *m, op.BackupID); err != nil {
				slog.Warn("restore hosted guest", "machine", m.ID, "error", err)
				return errors.Join(err, e.completeOperation(ctx, m, op, "FAILED"))
			}
			op.Phase = "starting"
			op.UpdatedAt = time.Now().UTC()
			m.ActiveOperation = &op
			if err := e.save(ctx, m); err != nil {
				return err
			}
		}
		action = "start"
	}
	if action == "restart" {
		if op.Phase != "starting" {
			if err := e.perform(ctx, m, "stop"); err != nil {
				return e.operationError(ctx, m, op, err)
			}
			op.Phase = "starting"
			op.UpdatedAt = time.Now().UTC()
			m.ActiveOperation = &op
			if err := e.save(ctx, m); err != nil {
				return err
			}
		}
		action = "start"
	}
	if err := e.perform(ctx, m, action); err != nil {
		return e.operationError(ctx, m, op, err)
	}
	return e.completeOperation(ctx, m, op, "SUCCEEDED")
}

func (e *Engine) operationError(ctx context.Context, m *api.Machine, op api.Operation, cause error) error {
	if !errors.Is(cause, errLifecycle) && m.State != api.Failed {
		return cause
	}
	slog.Warn("machine operation failed", "id", m.ID, "operation", op.ID, "action", op.Action, "error", cause)
	return errors.Join(cause, e.completeOperation(ctx, m, op, "FAILED"))
}

func (e *Engine) completeOperation(ctx context.Context, m *api.Machine, op api.Operation, result string) error {
	op.Status = result
	op.UpdatedAt = time.Now().UTC()
	if err := e.Store.SaveOperation(ctx, m.ID, op); err != nil {
		return err
	}
	m.ActiveOperation = nil
	return e.save(ctx, m)
}
