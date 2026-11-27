package qualification

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		name   string
		checks []Check
		want   string
	}{
		{"empty", nil, Unsupported},
		{"all pass", []Check{{Result: "PASS", Required: true}}, Supported},
		{"required failure", []Check{{Result: "FAIL", Required: true}}, Unsupported},
		{"required unknown", []Check{{Result: "UNKNOWN", Required: true}}, Unsupported},
		{"required warning", []Check{{Result: "WARN", Required: true}}, Unsupported},
		{"optional warning", []Check{{Result: "PASS", Required: true}, {Result: "WARN"}}, Limited},
		{"optional failure", []Check{{Result: "FAIL"}}, Limited},
		{"hard failure wins", []Check{{Result: "WARN"}, {Result: "FAIL", Required: true}}, Unsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Classify(c.checks); got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
}
