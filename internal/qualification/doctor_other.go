//go:build !linux

package qualification

import "time"

func Collect(_ string) Report {
	return Report{SchemaVersion: "1", ObservedAt: time.Now().UTC().Format(time.RFC3339), Classification: Unsupported, Checks: []Check{{Name: "operating_system", Result: "FAIL", Required: true, Detail: "Linux x86-64 and usable KVM required"}}}
}

func CollectConfigured(storagePath, hostConfigPath string) Report { return Collect(storagePath) }
