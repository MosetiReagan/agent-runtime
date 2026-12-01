//go:build linux

package qualification

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func read(path string) string {
	b, e := os.ReadFile(path)
	if e != nil {
		return "unavailable: " + e.Error()
	}
	return strings.TrimSpace(string(b))
}
func command(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(b)), e
}
func field(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) == name {
			return strings.TrimSpace(parts[1])
		}
	}
	return "unknown"
}
func hasVirtualizationFlag(cpuinfo string) bool {
	for _, line := range strings.Split(cpuinfo, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) != "flags" {
			continue
		}
		for _, f := range strings.Fields(parts[1]) {
			if f == "vmx" || f == "svm" {
				return true
			}
		}
	}
	return false
}
func hasCapability(status string, bit uint) bool {
	n, e := strconv.ParseUint(field(status, "CapEff"), 16, 64)
	return e == nil && bit < 64 && n&(uint64(1)<<bit) != 0
}
func ioctl(fd uintptr, request uintptr) (uintptr, error) {
	r, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, request, 0)
	if e != 0 {
		return 0, e
	}
	return r, nil
}
func probeKVM() (string, string) {
	f, e := os.OpenFile("/dev/kvm", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if e != nil {
		return "FAIL", e.Error()
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return "FAIL", e.Error()
	}
	if s.Mode()&os.ModeCharDevice == 0 {
		return "FAIL", "/dev/kvm is not a character device"
	}
	v, e := ioctl(f.Fd(), 0xAE00)
	if e != nil {
		return "FAIL", "KVM_GET_API_VERSION: " + e.Error()
	}
	if v != 12 {
		return "FAIL", fmt.Sprintf("KVM API %d; expected 12", v)
	}
	vm, e := ioctl(f.Fd(), 0xAE01)
	if e != nil {
		return "FAIL", "KVM_CREATE_VM: " + e.Error()
	}
	if e := syscall.Close(int(vm)); e != nil {
		return "FAIL", "close VM descriptor: " + e.Error()
	}
	return "PASS", "device opened read/write; API 12; empty KVM VM created and closed (no vCPU/guest boot)"
}

func probePIDFD() (string, string) {
	// pidfd_open is syscall 434 on the supported Linux x86-64 target.
	fd, _, errno := syscall.Syscall(434, uintptr(os.Getpid()), 0, 0)
	if errno != 0 {
		return "FAIL", "pidfd_open: " + errno.Error()
	}
	if err := syscall.Close(int(fd)); err != nil {
		return "FAIL", "close pidfd: " + err.Error()
	}
	return "PASS", "pidfd_open and close succeeded"
}

func Collect(storagePath string) Report {
	return CollectConfigured(storagePath, "")
}

func CollectConfigured(storagePath, hostConfigPath string) Report {
	r := collectHost(storagePath)
	r.Checks = appendHostConfigChecks(r.Checks, hostConfigPath, storagePath)
	r.Classification = Classify(r.Checks)
	return r
}

func collectHost(storagePath string) Report {
	r := Report{SchemaVersion: "1", ObservedAt: time.Now().UTC().Format(time.RFC3339)}
	add := func(n, result string, required bool, detail string) {
		r.Checks = append(r.Checks, Check{n, result, required, detail})
	}
	arch := "PASS"
	if runtime.GOARCH != "amd64" {
		arch = "FAIL"
	}
	add("architecture", arch, true, runtime.GOOS+"/"+runtime.GOARCH)
	kernel, e := command("uname", "-r")
	if e != nil {
		add("kernel", "WARN", false, e.Error())
	} else {
		add("kernel", "PASS", false, kernel)
	}
	if hasVirtualizationFlag(read("/proc/cpuinfo")) {
		add("cpu_virtualization_flags", "PASS", false, "vmx/svm exposed; not evidence of usable KVM")
	} else {
		add("cpu_virtualization_flags", "WARN", false, "vmx/svm not exposed; actual KVM probe is authoritative")
	}
	modules, _ := filepath.Glob("/sys/module/kvm*")
	if len(modules) > 0 {
		add("kvm_modules", "PASS", false, strings.Join(modules, ", "))
	} else {
		add("kvm_modules", "WARN", false, "none visible; module may be built in or unavailable")
	}
	s, d := probeKVM()
	add("kvm_device", s, true, d)
	s, d = probePIDFD()
	add("pidfd", s, true, d)
	controllers, e := os.ReadFile("/sys/fs/cgroup/cgroup.controllers")
	if e != nil {
		add("cgroups_v2", "FAIL", true, e.Error())
	} else {
		available := " " + strings.Join(strings.Fields(string(controllers)), " ") + " "
		result := "PASS"
		for _, c := range []string{"cpu", "memory", "pids"} {
			if !strings.Contains(available, " "+c+" ") {
				result = "FAIL"
			}
		}
		add("cgroups_v2", result, true, "controllers="+strings.TrimSpace(string(controllers)))
	}
	add("cgroup_delegation", "WARN", false, "read-only inspection cannot establish delegated limit enforcement; subtree="+read("/sys/fs/cgroup/cgroup.subtree_control"))
	status := read("/proc/self/status")
	add("available_cpu", "PASS", false, fmt.Sprintf("logical=%d; affinity=%s; root cpu.max=%s; membership=%s", runtime.NumCPU(), field(status, "Cpus_allowed_list"), read("/sys/fs/cgroup/cpu.max"), read("/proc/self/cgroup")))
	add("available_ram", "PASS", false, "host MemAvailable="+field(read("/proc/meminfo"), "MemAvailable")+"; root memory.max="+read("/sys/fs/cgroup/memory.max")+"; nested ancestor limits require operator review")
	var fs syscall.Statfs_t
	if e := syscall.Statfs(storagePath, &fs); e != nil {
		add("available_storage", "FAIL", true, e.Error())
	} else {
		result := "PASS"
		if fs.Bavail == 0 {
			result = "FAIL"
		}
		add("available_storage", result, true, fmt.Sprintf("path=%s available_bytes=%d filesystem_magic=0x%x", storagePath, fs.Bavail*uint64(fs.Bsize), uint64(fs.Type)))
	}
	mount, e := command("findmnt", "-n", "-o", "FSTYPE,OPTIONS", "-T", storagePath)
	if e != nil {
		add("filesystem", "WARN", false, e.Error())
	} else {
		add("filesystem", "WARN", false, mount+"; reflink/quotas require isolated scratch validation")
	}
	for _, cap := range []struct {
		name string
		bit  uint
		why  string
	}{{"cap_net_admin", 12, "TAP/nftables"}, {"cap_sys_admin", 21, "namespace isolation"}, {"cap_sys_chroot", 18, "Jailer chroot"}, {"cap_setuid", 7, "drop VMM identity"}, {"cap_setgid", 6, "drop VMM group"}, {"cap_mknod", 27, "Jailer device setup"}} {
		result := "FAIL"
		if hasCapability(status, cap.bit) {
			result = "PASS"
		}
		add(cap.name, result, true, cap.why)
	}
	if os.Geteuid() == 0 {
		add("provisioning_identity", "PASS", true, "root provisioning context; dedicated VMM identities still required")
	} else {
		add("provisioning_identity", "FAIL", true, "not root; current Jailer provisioning profile cannot run under this identity")
	}
	tun, e := os.OpenFile("/dev/net/tun", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if e != nil {
		add("tun_device", "FAIL", true, e.Error())
	} else {
		tun.Close()
		add("tun_device", "PASS", true, "open succeeded; no TAP interface created")
	}
	for _, name := range []string{"firecracker", "jailer", "ip", "nft", "unshare", "mkfs.ext4", "e2fsck"} {
		path, e := exec.LookPath(name)
		if e != nil {
			add(name, "FAIL", true, "not found in operator-controlled PATH")
			continue
		}
		if name == "firecracker" || name == "jailer" {
			v, e := command(path, "--version")
			if e != nil {
				add(name, "FAIL", true, e.Error()+": "+v)
			} else {
				add(name, "PASS", true, path+": "+v)
			}
		} else {
			add(name, "PASS", true, path)
		}
	}
	add("artifact_provenance", "WARN", false, "supported matching VMM/Jailer releases and image signatures not established by binary presence")
	v, e := command("systemd-detect-virt")
	if e != nil && v == "" {
		v = "unknown (not evidence of bare metal)"
	}
	add("host_environment", "WARN", false, v+"; actual guest boot still required")
	add("nested_virtualization", "WARN", false, "intel nested="+read("/sys/module/kvm_intel/parameters/nested")+"; amd nested="+read("/sys/module/kvm_amd/parameters/nested")+"; module values do not prove nested guest boot")
	r.Classification = Classify(r.Checks)
	return r
}
