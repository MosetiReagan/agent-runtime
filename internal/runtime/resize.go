package runtime

import (
	"context"
	"errors"

	"github.com/MosetiReagan/runstead/internal/machine"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type diskResizer interface {
	ValidateDiskResize(api.Machine) error
	ResizeDisk(context.Context, api.Machine) error
}

func (e *Engine) ResizeDisk(ctx context.Context, id, tenant string, size int) (api.Machine, error) {
	if !security.ID(id) || !security.ID(tenant) {
		return api.Machine{}, machine.ErrNotFound
	}
	if size < 1 || size > 1024 {
		return api.Machine{}, errors.New("disk allocation must be between 1 and 1024 GiB")
	}
	e.admission.Lock()
	m, unlock, err := e.reserveDiskGrowth(ctx, id, tenant, size)
	e.admission.Unlock()
	if err != nil {
		return m, err
	}
	defer unlock()
	if m.DiskResizePending {
		err = e.finishDiskGrowth(ctx, &m)
	}
	return m, err
}

func (e *Engine) reserveDiskGrowth(ctx context.Context, id, tenant string, size int) (api.Machine, func(), error) {
	unlock, err := e.machines.Lock(ctx, id)
	if err != nil {
		return api.Machine{}, nil, err
	}
	fail := func(m api.Machine, err error) (api.Machine, func(), error) {
		unlock()
		return m, nil, err
	}
	m, err := e.Store.Get(id, tenant)
	if err != nil {
		return fail(m, err)
	}
	if (m.State != api.Running && m.State != api.Stopped) || m.ActiveOperation != nil ||
		size < m.Resources.DiskGB || (m.DiskResizePending && size != m.Resources.DiskGB) {
		return fail(m, errors.New("disk growth conflicts with the current machine state or allocation"))
	}
	backend, ok := e.Backend.(diskResizer)
	if !ok {
		return fail(m, errors.New("backend lacks disk growth support"))
	}
	if m.Resources.DiskGB == size {
		return m, unlock, nil
	}
	if err := backend.ValidateDiskResize(m); err != nil {
		return fail(m, err)
	}
	if e.MaxDiskGB > 0 {
		list, err := e.Store.List("")
		if err != nil {
			return fail(m, err)
		}
		reserved := size - m.Resources.DiskGB
		for _, item := range list {
			if item.State != api.Destroyed {
				reserved += item.Resources.DiskGB
			}
		}
		if reserved > e.MaxDiskGB {
			return fail(m, errors.New("node disk capacity exceeded"))
		}
	}
	m.Resources.DiskGB, m.DiskResizePending = size, true
	if err := e.save(&m); err != nil {
		return fail(m, err)
	}
	return m, unlock, nil
}

func (e *Engine) finishDiskGrowth(ctx context.Context, m *api.Machine) error {
	backend, ok := e.Backend.(diskResizer)
	if !ok {
		return errors.New("backend lacks disk growth support")
	}
	if err := backend.ResizeDisk(ctx, *m); err != nil {
		return err
	}
	m.DiskResizePending = false
	return e.save(m)
}
