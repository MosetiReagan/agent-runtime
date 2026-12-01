//go:build linux

package qualification

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const provisionedIdentityCount = 1 << 16

type hostConfig struct {
	MaxDiskGB int `json:"max_disk_gb"`
	Backend   struct {
		Root    string          `json:"root"`
		UID     int             `json:"uid"`
		GID     int             `json:"gid"`
		Network json.RawMessage `json:"network"`
	} `json:"backend"`
}

func appendHostConfigChecks(checks []Check, path, storagePath string) []Check {
	add := func(name, result string, required bool, detail string) {
		checks = append(checks, Check{Name: name, Result: result, Required: required, Detail: detail})
	}
	if path == "" {
		return checks
	}
	file, err := os.Open(path)
	if err != nil {
		add("host_config", "FAIL", true, err.Error())
		return checks
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 1<<20 {
		add("host_config", "FAIL", true, "must be a protected regular file no larger than 1 MiB")
		return checks
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		add("host_config", "FAIL", true, "must be owned by root")
		return checks
	}
	data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	var cfg hostConfig
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err != nil || len(data) > 1<<20 || decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF {
		add("host_config", "FAIL", true, "invalid host configuration JSON or unknown field")
		return checks
	}
	if cfg.Backend.UID < 1 || cfg.Backend.GID < 1 || cfg.Backend.UID > int(^uint32(0))-provisionedIdentityCount ||
		cfg.Backend.GID > int(^uint32(0))-provisionedIdentityCount {
		add("identity_ranges", "FAIL", true, "configured VMM UID/GID bases cannot allocate the full 65536 identity range")
	} else if uidConflict := identityRangeConflict("/etc/passwd", cfg.Backend.UID); uidConflict != "" {
		add("identity_ranges", "FAIL", true, "configured VMM UID range conflicts with "+uidConflict)
	} else if gidConflict := identityRangeConflict("/etc/group", cfg.Backend.GID); gidConflict != "" {
		add("identity_ranges", "FAIL", true, "configured VMM GID range conflicts with "+gidConflict)
	} else {
		add("identity_ranges", "PASS", true, fmt.Sprintf("UID %d..%d and GID %d..%d are unused", cfg.Backend.UID,
			cfg.Backend.UID+provisionedIdentityCount-1, cfg.Backend.GID, cfg.Backend.GID+provisionedIdentityCount-1))
	}

	versionOutput, versionErr := command("systemctl", "--version")
	version, parseErr := systemdVersion(versionOutput)
	if versionErr != nil || parseErr != nil || version < 254 {
		add("systemd_version", "FAIL", true, fmt.Sprintf("systemd >= 254 required for DelegateSubgroup=supervisor; detected %q", versionOutput))
	} else {
		add("systemd_version", "PASS", true, fmt.Sprintf("systemd %d", version))
	}

	paths := map[string]string{"metadata_storage": storagePath, "jail_storage": cfg.Backend.Root}
	for name, candidate := range paths {
		if candidate == "" || !filepath.IsAbs(candidate) || filepath.Clean(candidate) != candidate {
			add(name, "FAIL", true, "configured storage path must be absolute and clean")
			continue
		}
		available, err := availableBytes(candidate)
		if err != nil {
			add(name, "FAIL", true, err.Error())
			continue
		}
		minimum := uint64(1 << 30)
		if cfg.MaxDiskGB > 0 && uint64(cfg.MaxDiskGB) <= ^uint64(0)/(1<<30) {
			minimum = uint64(cfg.MaxDiskGB) << 30
		}
		if available < minimum {
			add(name, "FAIL", true, fmt.Sprintf("available %d bytes; require at least %d bytes for configured disk capacity", available, minimum))
		} else {
			add(name, "PASS", true, fmt.Sprintf("available %d bytes; minimum %d bytes", available, minimum))
		}
	}
	if len(cfg.Backend.Network) > 0 && string(cfg.Backend.Network) != "null" {
		if _, err := command("nft", "list", "ruleset"); err != nil {
			add("nftables", "FAIL", true, "cannot inspect active nftables ruleset: "+err.Error())
		} else if _, err := command("conntrack", "-L", "-f", "ipv4"); err != nil {
			add("conntrack", "FAIL", true, "cannot query IPv4 connection tracking: "+err.Error())
		} else {
			add("network_tools", "PASS", true, "nftables ruleset and IPv4 conntrack are queryable")
		}
	} else {
		add("network_tools", "WARN", false, "routed networking is not configured; nftables and conntrack runtime probes skipped")
	}
	return checks
}

func identityRangeConflict(path string, base int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return path + " unavailable"
	}
	limit := base + provisionedIdentityCount
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 3 {
			continue
		}
		id, err := strconv.Atoi(fields[2])
		if err == nil && id >= base && id < limit {
			return fmt.Sprintf("%s entry %q (ID %d)", path, fields[0], id)
		}
	}
	return ""
}

func availableBytes(path string) (uint64, error) {
	for {
		if _, err := os.Stat(path); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return 0, err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return 0, fmt.Errorf("no existing parent for storage path %s", path)
		}
		path = parent
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, err
	}
	return fs.Bavail * uint64(fs.Bsize), nil
}

func systemdVersion(output string) (int, error) {
	var version int
	if _, err := fmt.Sscanf(strings.TrimSpace(output), "systemd %d", &version); err != nil || version < 1 {
		return 0, fmt.Errorf("unrecognized systemd version")
	}
	return version, nil
}
