package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MosetiReagan/runstead/internal/qualification"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func neverCollect(string, string) qualification.Report { panic("unexpected probe") }
func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"doctor", "--unknown"}, {"doctor", "extra"}} {
		var out, err bytes.Buffer
		if got := run(args, &out, &err, neverCollect); got != 2 {
			t.Fatalf("%v: %d", args, got)
		}
	}
}

func TestSharedStreamContracts(t *testing.T) {
	data, err := os.ReadFile("../../sdk/contracts/behavior.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Streams []struct {
			Name, Data, Stdout string
			Valid              bool
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range fixture.Streams {
		t.Run(scenario.Name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					fmt.Fprint(w, `{"id":"job"}`)
					return
				}
				fmt.Fprint(w, scenario.Data)
			}))
			defer server.Close()
			t.Setenv("RUNSTEAD_URL", server.URL)
			t.Setenv("RUNSTEAD_API_KEY", strings.Repeat("k", 40))
			var out, errOut bytes.Buffer
			code := run([]string{"exec", "workspace", "command"}, &out, &errOut, neverCollect)
			if scenario.Valid && (code != 0 || out.String() != scenario.Stdout) {
				t.Fatalf("code=%d output=%q error=%s", code, out.String(), errOut.String())
			}
			if !scenario.Valid && code == 0 {
				t.Fatal("invalid stream accepted")
			}
		})
	}
}

func TestRemoteDownloadRejectsOversizedFileAndRemovesPartialOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/machines/machine/files" || r.URL.Query().Get("path") != "large.bin" {
			t.Fatalf("request = %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = fmt.Fprint(w, strings.Repeat("x", (8<<20)+1))
	}))
	defer server.Close()
	t.Setenv("RUNSTEAD_URL", "")
	t.Setenv("RUNSTEAD_API_KEY", "")
	t.Setenv("AGENT_RUNTIME_URL", server.URL)
	t.Setenv("AGENT_RUNTIME_API_KEY", strings.Repeat("k", 40))
	destination := filepath.Join(t.TempDir(), "download.bin")
	var out, errOut bytes.Buffer
	code := run([]string{"files", "download", "machine", "large.bin", destination}, &out, &errOut, neverCollect)
	if code != 1 || !strings.Contains(errOut.String(), "download exceeds 8 MiB") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("partial file remains after rejection: %v", err)
	}
}
func TestHelp(t *testing.T) {
	var out, err bytes.Buffer
	if run([]string{"doctor", "--help"}, &out, &err, neverCollect) != 0 {
		t.Fatal(err.String())
	}
}

func TestRunsteadEnvironmentAndLegacyFallback(t *testing.T) {
	for _, name := range []string{"runstead", "legacy", "runstead-precedence"} {
		t.Run(name, func(t *testing.T) {
			for _, variable := range []string{"RUNSTEAD_URL", "RUNSTEAD_API_KEY", "AGENT_RUNTIME_URL", "AGENT_RUNTIME_API_KEY"} {
				t.Setenv(variable, "")
			}
			key := strings.Repeat("r", 40)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/machines" || r.Header.Get("Authorization") != "Bearer "+key {
					t.Errorf("unexpected request path or tenant credential")
					http.Error(w, "unexpected request", http.StatusUnauthorized)
					return
				}
				_, _ = fmt.Fprint(w, `{"machines":[]}`)
			}))
			defer server.Close()
			if name == "legacy" {
				t.Setenv("AGENT_RUNTIME_URL", server.URL)
				t.Setenv("AGENT_RUNTIME_API_KEY", key)
			} else {
				t.Setenv("RUNSTEAD_URL", server.URL)
				t.Setenv("RUNSTEAD_API_KEY", key)
				if name == "runstead-precedence" {
					t.Setenv("AGENT_RUNTIME_URL", "http://127.0.0.1:1")
					t.Setenv("AGENT_RUNTIME_API_KEY", strings.Repeat("l", 40))
				}
			}
			var out, errOut bytes.Buffer
			if code := run([]string{"machines", "list"}, &out, &errOut, neverCollect); code != 0 {
				t.Fatalf("code=%d stderr=%s", code, errOut.String())
			}
			if !strings.Contains(out.String(), `"machines":[]`) {
				t.Fatalf("unexpected response: %s", out.String())
			}
		})
	}
}
func TestVersion(t *testing.T) {
	var out, err bytes.Buffer
	if run([]string{"version"}, &out, &err, neverCollect) != 0 || out.String() != api.Version+"\n" {
		t.Fatal(out.String(), err.String())
	}
}
func TestDoctorJSON(t *testing.T) {
	for _, classification := range []string{qualification.Supported, qualification.Limited, qualification.Unsupported} {
		t.Run(classification, func(t *testing.T) {
			var out, err bytes.Buffer
			collect := func(path, hostConfig string) qualification.Report {
				if path != "/scratch" {
					t.Fatalf("path %q", path)
				}
				if hostConfig != "" {
					t.Fatalf("unexpected host config %q", hostConfig)
				}
				return qualification.Report{SchemaVersion: "1", Classification: classification, Checks: []qualification.Check{{Name: "unit_fixture", Result: "PASS"}}}
			}
			code := run([]string{"doctor", "--json", "--storage-path", "/scratch"}, &out, &err, collect)
			want := 0
			if classification == qualification.Unsupported {
				want = 1
			}
			if code != want {
				t.Fatalf("code %d want %d", code, want)
			}
			var report qualification.Report
			if e := json.Unmarshal(out.Bytes(), &report); e != nil {
				t.Fatal(e)
			}
			if report.Classification != classification {
				t.Fatal(report)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("writer failed") }
func TestWriteFailure(t *testing.T) {
	var err bytes.Buffer
	collect := func(string, string) qualification.Report {
		return qualification.Report{Classification: qualification.Unsupported}
	}
	for _, args := range [][]string{{"doctor", "--json"}, {"doctor"}, {"version"}} {
		if run(args, failingWriter{}, &err, collect) != 1 {
			t.Fatalf("did not propagate write error: %v", args)
		}
	}
}
