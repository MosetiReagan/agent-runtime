package firecracker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MosetiReagan/runstead/internal/networking"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

func (b *Backend) jailerArguments(m api.Machine, uid, gid int, network *networking.RoutedPlan) ([]string, map[string]string) {
	cpuMax := fmt.Sprintf("%d 100000", m.Resources.CPU*100000)
	memoryMax := strconv.FormatInt((int64(m.Resources.MemoryMB)+128)<<20, 10)
	const pidsMax = "128"
	args := []string{
		"--id", m.ID, "--exec-file", b.manifest.Artifacts["firecracker"].Path, "--uid", strconv.Itoa(uid), "--gid", strconv.Itoa(gid),
		"--chroot-base-dir", b.cfg.Root, "--cgroup-version", "2", "--parent-cgroup", b.cfg.CgroupParent,
		"--cgroup", "cpu.max=" + cpuMax, "--cgroup", "memory.max=" + memoryMax,
		"--cgroup", "pids.max=" + pidsMax, "--resource-limit", "no-file=256",
		"--resource-limit", "fsize=1099511627776",
	}
	if network != nil {
		args = append(args, "--netns", network.NamespacePath())
	}
	args = append(args, "--", "--api-sock", "/api.sock")
	return args, map[string]string{"cpu.max": cpuMax, "memory.max": memoryMax, "pids.max": pidsMax}
}

func (b *Backend) configureVMM(ctx context.Context, client *http.Client, m api.Machine, network *networking.RoutedPlan) error {
	put := func(path string, value any) error {
		data, e := json.Marshal(value)
		if e != nil {
			return e
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodPut, "http://vmm"+path, bytes.NewReader(data))
		if e != nil {
			return e
		}
		req.Header.Set("Content-Type", "application/json")
		resp, e := client.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			return fmt.Errorf("VMM configuration %s rejected: %d", path, resp.StatusCode)
		}
		return nil
	}
	for _, item := range []struct {
		path string
		body any
	}{
		{"/machine-config", map[string]any{"vcpu_count": m.Resources.CPU, "mem_size_mib": m.Resources.MemoryMB}},
		{"/boot-source", map[string]string{"kernel_image_path": "/kernel", "boot_args": "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda rw init=/sbin/init " + protocol.BootstrapArgument}},
		{"/drives/rootfs", map[string]any{"drive_id": "rootfs", "path_on_host": "/rootfs.ext4", "is_root_device": true, "is_read_only": false}},
		{"/drives/bootstrap", map[string]any{"drive_id": "bootstrap", "path_on_host": "/bootstrap.raw", "is_root_device": false, "is_read_only": true}},
		{"/vsock", map[string]any{"guest_cid": 3, "uds_path": "/vsock.sock"}},
	} {
		if err := put(item.path, item.body); err != nil {
			return err
		}
	}
	if network != nil {
		interfaceConfig := map[string]any{
			"iface_id": "eth0", "host_dev_name": network.Plan.Tap, "guest_mac": network.Plan.GuestMAC,
		}
		for field, limit := range map[string]int{
			"rx_rate_limiter": b.cfg.Network.IngressKiB, "tx_rate_limiter": b.cfg.Network.EgressKiB,
		} {
			if limit > 0 {
				interfaceConfig[field] = map[string]any{"bandwidth": map[string]int{"size": limit * 1024, "refill_time": 1000}}
			}
		}
		err := put("/network-interfaces/eth0", interfaceConfig)
		if err != nil {
			return err
		}
	}
	return put("/actions", map[string]string{"action_type": "InstanceStart"})
}
