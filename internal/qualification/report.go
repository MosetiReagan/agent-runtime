// Package qualification performs host preflight checks. It never installs
// software, loads kernel modules, alters firewall rules or changes device access.
package qualification

const (
	Supported   = "SUPPORTED"
	Limited     = "SUPPORTED_WITH_LIMITATIONS"
	Unsupported = "UNSUPPORTED"
)

// Check results are diagnostic PASS/WARN/FAIL, distinct from implementation
// maturity labels such as IMPLEMENTED, VERIFIED and BLOCKED in project reports.
type Check struct {
	Name     string `json:"name"`
	Result   string `json:"result"`
	Required bool   `json:"required"`
	Detail   string `json:"detail"`
}

type Report struct {
	SchemaVersion  string  `json:"schema_version"`
	ObservedAt     string  `json:"observed_at"`
	Classification string  `json:"classification"`
	Checks         []Check `json:"checks"`
}

func Classify(checks []Check) string {
	if len(checks) == 0 {
		return Unsupported
	}
	limited := false
	for _, c := range checks {
		if c.Required && c.Result != "PASS" {
			return Unsupported
		}
		if c.Result != "PASS" {
			limited = true
		}
	}
	if limited {
		return Limited
	}
	return Supported
}
