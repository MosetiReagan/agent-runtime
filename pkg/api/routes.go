package api

import (
	"slices"
	"strings"
)

// RejectMethod returns the Allow value for a known public route when the
// supplied method is unsupported. Resource authorization remains in the handler.
func RejectMethod(method, path string) string {
	allowed := publicMethods(path)
	if slices.Contains(allowed, method) {
		return ""
	}
	return strings.Join(allowed, ", ")
}

func publicMethods(path string) []string {
	const get, post, patch, delete = "GET", "POST", "PATCH", "DELETE"
	switch path {
	case "/v1/health", "/v1/version", "/v1/nodes", "/metrics":
		return []string{get}
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "v1" || parts[1] != "machines" {
		return nil
	}
	switch len(parts) {
	case 2:
		return []string{get, post}
	case 3:
		return []string{get, delete}
	case 4:
		switch parts[3] {
		case "start", "stop", "restart", "exec":
			return []string{post}
		case "disk":
			return []string{patch}
		case "operations":
			return []string{get}
		case "files":
			return []string{get, post, delete}
		case "checkpoints", "backups":
			return []string{get, post}
		}
	case 5:
		switch parts[3] {
		case "executions":
			return []string{get}
		case "checkpoints":
			return []string{delete}
		}
	case 6:
		switch {
		case parts[3] == "executions" && parts[5] == "stream":
			return []string{get}
		case parts[3] == "executions" && parts[5] == "cancel":
			return []string{post}
		case (parts[3] == "checkpoints" || parts[3] == "backups") && parts[5] == "restore":
			return []string{post}
		}
	}
	return nil
}
