package firecracker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

func (b *Backend) ValidateDiskResize(m api.Machine) error {
	if m.State != api.Running {
		return nil
	}
	record, err := b.readReceipt(m.ID)
	if err != nil {
		return err
	}
	if !record.Ready || !record.LiveResize {
		return errors.New("restart the guest with the current runtime before live disk growth")
	}
	return nil
}

func (b *Backend) ResizeDisk(ctx context.Context, m api.Machine) error {
	release, err := b.operations.Lock(ctx, m.ID)
	if err != nil {
		return err
	}
	defer release()
	if err := b.ValidateDiskResize(m); err != nil {
		return err
	}
	record, err := b.readReceipt(m.ID)
	if err != nil {
		return err
	}
	if m.State == api.Running {
		process, err := b.process(record)
		if err != nil {
			return err
		}
		if process == nil {
			return errors.New("live disk growth requires a running VMM")
		}
		process.Close()
	}
	if err := storage.SizeDisk(b.Disk(m.ID), int64(m.Resources.DiskGB)<<30, b.cfg.ReserveDiskSpace); err != nil {
		return err
	}
	if m.State == api.Stopped {
		return nil
	}
	jail := b.jailAt(m.ID, record.JailBase)
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", filepath.Join(jail, "api.sock"))
	}}
	defer transport.CloseIdleConnections()
	vmm := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, "http://vmm/drives/rootfs",
		bytes.NewBufferString(`{"drive_id":"rootfs","path_on_host":"/rootfs.ext4"}`))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := vmm.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("Firecracker drive refresh returned %d", resp.StatusCode)
	}
	guest := protocol.NewGuestClient(filepath.Join(jail, "vsock.sock"), record.Token, record.RotatingToken)
	defer guest.HTTP.CloseIdleConnections()
	resp, err = guest.Do(ctx, http.MethodPost, "/disk/grow", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("guest filesystem resize returned %d", resp.StatusCode)
	}
	return nil
}
