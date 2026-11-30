package security

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/MosetiReagan/runstead/pkg/api"
	"regexp"
	"strings"
)

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func ID(s string) bool { return idRE.MatchString(s) }
func ValidIdempotencyKey(key string) bool {
	return len(key) > 0 && len(key) <= 128 && !strings.ContainsRune(key, 0)
}
func RandomID() (string, error) {
	b := make([]byte, 16)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func ValidateCreate(c api.CreateRequest) error {
	if !ID(c.Template) {
		return errors.New("invalid template")
	}
	if c.Persistence && c.DiscardDiskOnStop {
		return errors.New("discard_disk_on_stop conflicts with persistence")
	}
	if c.Resources.CPU < 1 || c.Resources.CPU > 32 || c.Resources.MemoryMB < 128 || c.Resources.MemoryMB > 65536 || c.Resources.DiskGB < 1 || c.Resources.DiskGB > 1024 {
		return errors.New("resource limits out of range")
	}
	if len(c.Ports) > 8 {
		return errors.New("too many published ports")
	}
	ports := map[struct {
		protocol string
		port     int
	}]bool{}
	for _, port := range c.Ports {
		key := struct {
			protocol string
			port     int
		}{port.Protocol, port.HostPort}
		if (port.Protocol != "tcp" && port.Protocol != "udp") || port.HostPort < 1024 || port.HostPort > 65535 ||
			port.GuestPort < 1 || port.GuestPort > 65535 || ports[key] {
			return errors.New("invalid or duplicate published port")
		}
		ports[key] = true
	}

	return nil
}
