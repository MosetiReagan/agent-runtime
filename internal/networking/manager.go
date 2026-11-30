package networking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
)

// Manager owns durable network allocations within a locked supervisor root.
// The caller cleans up only after the VMM exits.
type Manager struct {
	root   string
	config *Config
	mu     sync.Mutex
}

func NewManager(root string, config *Config) (*Manager, error) {
	if config != nil {
		if config.Publish != nil {
			if err := config.Publish.validate(); err != nil {
				return nil, err
			}
		}
		if config.IngressKiB < 0 || config.EgressKiB < 0 || config.IngressKiB > 10<<20 || config.EgressKiB > 10<<20 {
			return nil, errors.New("invalid network bandwidth limit")
		}
		if config.ReservationRoot != "" {
			if !filepath.IsAbs(config.ReservationRoot) || filepath.Clean(config.ReservationRoot) != config.ReservationRoot {
				return nil, errors.New("shared reservation directory must be an absolute path")
			}
			root = config.ReservationRoot
		}
		_, err := BuildRouted("network-validation", 0, config.Uplink, config.Policy, config.ManagementCIDRs)
		if err != nil {
			return nil, err
		}
	}
	return &Manager{root: root, config: config}, nil
}

func (m *Manager) Prepare(ctx context.Context, id string, uid int, ports []api.PublishedPort) (*RoutedPlan, error) {
	if m.config == nil {
		if len(ports) != 0 {
			return nil, errors.New("networking is disabled")
		}
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !security.ID(id) || uid < 1 {
		return nil, errors.New("invalid network reservation owner")
	}
	if err := os.MkdirAll(m.root, 0700); err != nil {
		return nil, err
	}
	if err := storage.SyncDirectory(filepath.Dir(m.root)); err != nil {
		return nil, err
	}
	release, err := m.lock()
	if err != nil {
		return nil, err
	}
	defer release()
	used, reserved, err := m.reservations()
	if err != nil {
		return nil, err
	}
	publication, err := m.publication(ctx, ports, reserved)
	if err != nil {
		return nil, err
	}
	routes, err := m.hostRoutes(ctx)
	if err != nil {
		return nil, err
	}
	for slot := 0; slot < slotCount; slot++ {
		if used[slot] {
			continue
		}
		config := m.config
		plan, err := BuildRouted(id, slot, config.Uplink, config.Policy, config.ManagementCIDRs)
		if err != nil {
			return nil, err
		}
		plan.Publish = publication
		if overlaps(routes, netip.MustParsePrefix(plan.Plan.Subnet), netip.MustParsePrefix(plan.TransitSubnet)) {
			continue
		}
		if err := plan.checkNames(ctx); err != nil {
			return nil, err
		}
		if _, err := os.Lstat(m.path(id)); !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("machine has an unreleased network reservation")
		}
		data, err := json.Marshal(plan)
		if err != nil {
			return nil, err
		}
		if err := storage.WritePrivateFile(m.path(id), data); err != nil {
			return nil, err
		}
		if err := plan.apply(ctx, uid, run); err != nil {
			return nil, err
		}
		return &plan, nil
	}
	return nil, errors.New("no network address slot is available on this host")
}

func (m *Manager) path(id string) string { return filepath.Join(m.root, id+".json") }

func (m *Manager) read(id string) (RoutedPlan, error) {
	if !security.ID(id) {
		return RoutedPlan{}, errors.New("invalid network reservation owner")
	}
	data, err := os.ReadFile(m.path(id))
	if err != nil {
		return RoutedPlan{}, err
	}
	var plan RoutedPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return plan, err
	}
	if plan.Plan.MachineID != id {
		return plan, errors.New("network reservation owner mismatch")
	}
	return plan, plan.Validate()
}

func (m *Manager) reservations() (map[int]bool, map[string]bool, error) {
	files, err := os.ReadDir(m.root)
	if err != nil {
		return nil, nil, err
	}
	used := make(map[int]bool)
	reserved := make(map[string]bool)
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok {
			continue
		}
		if !file.Type().IsRegular() {
			return nil, nil, errors.New("invalid network reservation file")
		}
		plan, err := m.read(id)
		if err != nil {
			return nil, nil, err
		}
		if used[plan.Slot] {
			return nil, nil, errors.New("duplicate network reservation")
		}
		used[plan.Slot] = true
		if plan.Publish != nil {
			for _, port := range plan.Publish.Ports {
				key := plan.Publish.Policy.Address + "/" + portKey(port)
				if reserved[key] {
					return nil, nil, errors.New("duplicate published port lease")
				}
				reserved[key] = true
			}
		}
	}
	return used, reserved, nil
}

func (m *Manager) hostRoutes(ctx context.Context) ([]netip.Prefix, error) {
	forwarding, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if err != nil || strings.TrimSpace(string(forwarding)) != "1" {
		return nil, errors.New("host IPv4 forwarding must be operator-enabled")
	}
	uplink, err := net.InterfaceByName(m.config.Uplink)
	if err != nil || uplink.Flags&net.FlagLoopback != 0 || uplink.Flags&net.FlagUp == 0 || strings.HasPrefix(uplink.Name, "arh") {
		return nil, errors.New("routed networking requires an active host uplink")
	}
	for _, binary := range []string{"ip", "nft", "sysctl", "conntrack"} {
		if _, err := networkTool(binary); err != nil {
			return nil, err
		}
	}
	output, err := run(ctx, "", "ip", "-j", "-4", "route", "show", "table", "all")
	if err != nil {
		return nil, err
	}
	var records []struct {
		Destination string `json:"dst"`
	}
	if err := json.Unmarshal(output, &records); err != nil {
		return nil, err
	}
	var routes []netip.Prefix
	for _, record := range records {
		if record.Destination == "default" {
			continue
		}
		if address, err := netip.ParseAddr(record.Destination); err == nil && address.Is4() {
			routes = append(routes, netip.PrefixFrom(address, 32))
			continue
		}
		prefix, err := netip.ParsePrefix(record.Destination)
		if err != nil || !prefix.Addr().Is4() {
			return nil, fmt.Errorf("unexpected IPv4 route destination %q", record.Destination)
		}
		if prefix.Bits() != 0 {
			routes = append(routes, prefix.Masked())
		}
	}
	return routes, nil
}

func networkTool(name string) (string, error) {
	for _, dir := range []string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return path, nil
		}
	}
	return "", fmt.Errorf("routed networking requires %s on the host", name)
}

func overlaps(routes []netip.Prefix, guest, transit netip.Prefix) bool {
	for _, route := range routes {
		if route.Overlaps(guest) || route.Overlaps(transit) {
			return true
		}
	}
	return false
}

func (r RoutedPlan) checkNames(ctx context.Context) error {
	for _, path := range []string{r.NamespacePath(), filepath.Join("/sys/class/net", r.Plan.HostVeth)} {
		_, err := os.Lstat(path)
		if err == nil {
			return fmt.Errorf("network resource already exists: %s", path)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	present, err := r.hasTable(ctx)
	if err != nil {
		return err
	}
	if present {
		return errors.New("network firewall table already exists")
	}
	return nil
}

func (r RoutedPlan) hasTable(ctx context.Context) (bool, error) {
	output, err := run(ctx, "", "nft", "list", "tables")
	if err != nil {
		return false, err
	}
	name := "table inet " + r.Table
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == name {
			return true, nil
		}
	}
	return false, nil
}

func (m *Manager) Cleanup(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	release, err := m.lock()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	plan, err := m.read(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := plan.cleanup(ctx); err != nil {
		return err
	}
	if err := os.Remove(m.path(id)); err != nil {
		return err
	}
	return storage.SyncDirectory(m.root)
}

func (r RoutedPlan) cleanup(ctx context.Context) error {
	// A veth's initial hardware address is recorded before creation and lets
	// cleanup distinguish a conflicting interface from an owned one.
	path := filepath.Join("/sys/class/net", r.Plan.HostVeth, "address")
	data, err := os.ReadFile(path)
	if err == nil {
		if strings.TrimSpace(string(data)) != r.Plan.HostMAC {
			return errors.New("refusing to remove an unowned network interface")
		}
		if _, err := run(ctx, "", "ip", "link", "delete", "dev", r.Plan.HostVeth); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Deleting the veth also drops its owned routes. Delete the namespace if
	// its mount survived, then evict old NAT state before the address is reused.
	if _, err := os.Lstat(r.NamespacePath()); err == nil {
		if _, err := run(ctx, "", "ip", "netns", "delete", r.Plan.Namespace); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := evictGuestConnections(ctx, r.Plan.GuestIP, run); err != nil {
		return err
	}
	present, err := r.hasTable(ctx)
	if err != nil || !present {
		return err
	}
	rules, err := run(ctx, "", "nft", "list", "table", "inet", r.Table)
	if err != nil {
		return err
	}
	if !strings.Contains(string(rules), "\n\tcomment \""+r.owner()+"\"") {
		return errors.New("refusing to remove an unowned firewall table")
	}
	_, err = run(ctx, "", "nft", "delete", "table", "inet", r.Table)
	return err
}

func evictGuestConnections(ctx context.Context, guestIP string, execute commandRunner) error {
	// Egress has the guest as original source; published ingress has it as
	// reply source after DNAT. Evict both before releasing this guest's lease.
	// Never select the external client or public address shared by other VMs.
	for _, direction := range []string{"--orig-src", "--reply-src"} {
		output, err := execute(ctx, "", "conntrack", "-D", "-f", "ipv4", direction, guestIP)
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(output), "0 flow entries have been deleted") {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) lock() (func(), error) {
	info, err := os.Lstat(m.root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return nil, errors.New("reservation directory must be protected and root-owned")
	}
	fd, err := syscall.Open(filepath.Join(m.root, ".lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return func() { _ = syscall.Close(fd) }, nil
}
