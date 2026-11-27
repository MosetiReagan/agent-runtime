package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// The CLI defaults to the restricted local Unix socket. Remote credentials are
// accepted only over TLS or explicit loopback for a local TLS-terminating proxy.
func remoteClient() (*http.Client, string, error) {
	endpoint := os.Getenv("AGENT_RUNTIME_URL")
	if endpoint == "" {
		endpoint = "unix:///run/agent-runtime/host.sock"
	}
	u, e := url.Parse(endpoint)
	if e != nil {
		return nil, "", e
	}
	if u.Scheme == "unix" {
		if !strings.HasPrefix(u.Path, "/") {
			return nil, "", errors.New("absolute Unix socket required")
		}
		tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", u.Path)
		}}
		return &http.Client{Transport: tr, Timeout: 310 * time.Second}, "http://runtime", nil
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1")) {
		return nil, "", errors.New("remote endpoint requires HTTPS")
	}
	return &http.Client{Timeout: 310 * time.Second}, strings.TrimRight(endpoint, "/"), nil
}
func remoteRequest(method, path string, body any, key string) (*http.Response, error) {
	client, base, e := remoteClient()
	if e != nil {
		return nil, e
	}
	token := os.Getenv("AGENT_RUNTIME_API_KEY")
	if len(token) < 32 {
		return nil, errors.New("AGENT_RUNTIME_API_KEY must contain at least 32 characters")
	}
	var reader io.Reader
	if body != nil {
		data, e := json.Marshal(body)
		if e != nil {
			return nil, e
		}
		reader = bytes.NewReader(data)
	}
	req, e := http.NewRequest(method, base+path, reader)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, b)
	}
	return resp, nil
}
func printRemote(out io.Writer, method, path string, body any, key string) error {
	resp, e := remoteRequest(method, path, body, key)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	_, e = io.Copy(out, io.LimitReader(resp.Body, 12<<20))
	if e == nil {
		_, e = fmt.Fprintln(out)
	}
	return e
}
func remoteUsage(out io.Writer) {
	fmt.Fprintln(out, `runtime commands:
  machines create TEMPLATE [CPU MEMORY_MB DISK_GB]
  machines list | inspect ID | start ID | stop ID | restart ID | delete ID
  exec MACHINE_ID COMMAND...
  files upload MACHINE_ID LOCAL_PATH GUEST_PATH
  files download MACHINE_ID GUEST_PATH LOCAL_PATH
  files list MACHINE_ID GUEST_PATH | delete MACHINE_ID GUEST_PATH
  checkpoints create MACHINE_ID | list MACHINE_ID | restore MACHINE_ID CHECKPOINT_ID
  backups create MACHINE_ID | list MACHINE_ID | restore MACHINE_ID BACKUP_ID [SOURCE_MACHINE_ID]
  nodes list
Environment: AGENT_RUNTIME_API_KEY, AGENT_RUNTIME_URL (Unix socket by default).`)
}
func runRemote(args []string, out, errOut io.Writer) int {
	fail := func(e error) int { fmt.Fprintln(errOut, e); return 1 }
	if len(args) == 0 {
		remoteUsage(errOut)
		return 2
	}
	escape := url.PathEscape
	switch args[0] {
	case "machines":
		if len(args) < 2 {
			remoteUsage(errOut)
			return 2
		}
		action := args[1]
		if action == "list" && len(args) == 2 {
			if e := printRemote(out, "GET", "/v1/machines", nil, ""); e != nil {
				return fail(e)
			}
			return 0
		}
		if action == "create" && (len(args) == 3 || len(args) == 6) {
			cpu, mem, disk := 1, 512, 1
			if len(args) == 6 {
				if _, e := fmt.Sscan(strings.Join(args[3:], " "), &cpu, &mem, &disk); e != nil {
					return fail(e)
				}
			}
			random := make([]byte, 16)
			if _, e := rand.Read(random); e != nil {
				return fail(e)
			}
			body := map[string]any{"template": args[2], "resources": map[string]int{"cpu": cpu, "memory_mb": mem, "disk_gb": disk}, "persistence": true}
			if e := printRemote(out, "POST", "/v1/machines", body, hex.EncodeToString(random)); e != nil {
				return fail(e)
			}
			return 0
		}
		if len(args) != 3 {
			remoteUsage(errOut)
			return 2
		}
		path := "/v1/machines/" + escape(args[2])
		method := "POST"
		switch action {
		case "inspect":
			method = "GET"
		case "delete":
			method = "DELETE"
		case "start", "stop", "restart":
			path += "/" + action
		default:
			remoteUsage(errOut)
			return 2
		}
		if e := printRemote(out, method, path, nil, ""); e != nil {
			return fail(e)
		}
		return 0
	case "exec":
		if len(args) < 3 {
			remoteUsage(errOut)
			return 2
		}
		path := "/v1/machines/" + escape(args[1])
		resp, e := remoteRequest("POST", path+"/exec", map[string]any{"command": strings.Join(args[2:], " "), "timeout_seconds": 300}, "")
		if e != nil {
			return fail(e)
		}
		var execution struct {
			ID string `json:"id"`
		}
		e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&execution)
		resp.Body.Close()
		if e != nil {
			return fail(e)
		}
		resp, e = remoteRequest("GET", path+"/executions/"+escape(execution.ID)+"/stream", nil, "")
		if e != nil {
			return fail(e)
		}
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 4096), 4<<20)
		exit := 0
		finished := false
		for scanner.Scan() {
			var event struct {
				Type     string `json:"type"`
				Stdout   string `json:"stdout"`
				Stderr   string `json:"stderr"`
				ExitCode int    `json:"exit_code"`
			}
			if e = json.Unmarshal(scanner.Bytes(), &event); e != nil {
				return fail(e)
			}
			fmt.Fprint(out, event.Stdout)
			fmt.Fprint(errOut, event.Stderr)
			if event.Type == "exit" {
				exit = event.ExitCode
				finished = true
			}
		}
		if e = scanner.Err(); e != nil {
			return fail(e)
		}
		if !finished {
			return fail(errors.New("execution stream ended before an exit result"))
		}
		if exit < 0 || exit > 255 {
			return 1
		}
		return exit
	case "files":
		if len(args) < 4 {
			remoteUsage(errOut)
			return 2
		}
		path := "/v1/machines/" + escape(args[2]) + "/files?path="
		switch args[1] {
		case "upload":
			if len(args) != 5 {
				return 2
			}
			f, e := os.Open(args[3])
			if e != nil {
				return fail(e)
			}
			data, e := io.ReadAll(io.LimitReader(f, (8<<20)+1))
			f.Close()
			if e != nil {
				return fail(e)
			}
			if len(data) > 8<<20 {
				return fail(errors.New("upload exceeds 8 MiB"))
			}
			if e = printRemote(out, "POST", path+url.QueryEscape(args[4]), map[string]string{"content_base64": base64.StdEncoding.EncodeToString(data)}, ""); e != nil {
				return fail(e)
			}
			return 0
		case "download":
			if len(args) != 5 {
				return 2
			}
			resp, e := remoteRequest("GET", path+url.QueryEscape(args[3]), nil, "")
			if e != nil {
				return fail(e)
			}
			defer resp.Body.Close()
			f, e := os.OpenFile(args[4], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return fail(e)
			}
			_, e = io.Copy(f, io.LimitReader(resp.Body, (8<<20)+1))
			ce := f.Close()
			if e != nil {
				return fail(e)
			}
			if ce != nil {
				return fail(ce)
			}
			return 0
		case "list":
			if e := printRemote(out, "GET", path+url.QueryEscape(args[3]), nil, ""); e != nil {
				return fail(e)
			}
			return 0
		case "delete":
			if e := printRemote(out, "DELETE", path+url.QueryEscape(args[3]), nil, ""); e != nil {
				return fail(e)
			}
			return 0
		}
	case "checkpoints", "backups":
		if len(args) < 3 {
			return 2
		}
		path := "/v1/machines/" + escape(args[2]) + "/" + args[0]
		method := "POST"
		switch args[1] {
		case "create":
			if len(args) != 3 {
				return 2
			}
		case "list":
			if len(args) != 3 {
				return 2
			}
			method = "GET"
		case "restore":
			if len(args) != 4 && !(args[0] == "backups" && len(args) == 5) {
				return 2
			}
			path += "/" + escape(args[3]) + "/restore"
			if len(args) == 5 {
				path += "?source_machine=" + url.QueryEscape(args[4])
			}
		default:
			return 2
		}
		if e := printRemote(out, method, path, nil, ""); e != nil {
			return fail(e)
		}
		return 0
	case "nodes":
		if len(args) == 2 && args[1] == "list" {
			if e := printRemote(out, "GET", "/v1/nodes", nil, ""); e != nil {
				return fail(e)
			}
			return 0
		}
	}
	remoteUsage(errOut)
	return 2
}
