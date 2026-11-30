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
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

// The CLI defaults to the restricted local Unix socket. Remote credentials are
// accepted only over TLS or explicit loopback for a local TLS-terminating proxy.
func remoteClient() (*http.Client, string, error) {
	endpoint := os.Getenv("RUNSTEAD_URL")
	if endpoint == "" {
		endpoint = os.Getenv("AGENT_RUNTIME_URL")
	}
	if endpoint == "" {
		endpoint = "unix:///run/agent-runtime/host.sock"
	}
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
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
		return &http.Client{Transport: tr, Timeout: 310 * time.Second, CheckRedirect: noRedirect}, "http://runtime", nil
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1")) {
		return nil, "", errors.New("remote endpoint requires HTTPS")
	}
	return &http.Client{Timeout: 310 * time.Second, CheckRedirect: noRedirect}, strings.TrimRight(endpoint, "/"), nil
}
func remoteRequest(method, path string, body any, key string) (*http.Response, error) {
	client, base, e := remoteClient()
	if e != nil {
		return nil, e
	}
	token := os.Getenv("RUNSTEAD_API_KEY")
	if token == "" {
		token = os.Getenv("AGENT_RUNTIME_API_KEY")
	}
	if len(token) < 32 {
		return nil, errors.New("RUNSTEAD_API_KEY must contain at least 32 characters")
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
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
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
	const limit = 12 << 20
	payload, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return e
	}
	if len(payload) > limit || !json.Valid(payload) {
		return errors.New("runtime response is oversized or invalid JSON")
	}
	_, e = fmt.Fprintln(out, strings.TrimRight(string(payload), "\r\n"))
	return e
}

func printMachines(out io.Writer) error {
	machines := []json.RawMessage{}
	cursor := ""
	for {
		path := "/v1/machines"
		if cursor != "" {
			path += "?after=" + url.QueryEscape(cursor)
		}
		resp, err := remoteRequest("GET", path, nil, "")
		if err != nil {
			return err
		}
		var page struct {
			Machines []json.RawMessage `json:"machines"`
			Next     string            `json:"next_cursor"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 12<<20)).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return err
		}
		machines = append(machines, page.Machines...)
		if page.Next == "" {
			return json.NewEncoder(out).Encode(map[string]any{"machines": machines})
		}
		if page.Next <= cursor || len(page.Machines) == 0 {
			return errors.New("invalid machine list cursor")
		}
		cursor = page.Next
	}
}
func remoteUsage(out io.Writer) {
	fmt.Fprintln(out, `runstead commands:
  machines create TEMPLATE [CPU MEMORY_MB DISK_GB] [--port tcp:HOST:GUEST] [--idempotency-key KEY] [--discard-disk-on-stop]
  machines list | inspect ID | start ID | stop ID | restart ID | delete ID
  machines operations ID | resize-disk ID DISK_GB
  images list | inspect ID
  usage
  exec MACHINE_ID COMMAND...
  files upload MACHINE_ID LOCAL_PATH GUEST_PATH
  files download MACHINE_ID GUEST_PATH LOCAL_PATH
  files list MACHINE_ID GUEST_PATH | delete MACHINE_ID GUEST_PATH
  checkpoints create MACHINE_ID | list MACHINE_ID | restore MACHINE_ID CHECKPOINT_ID | delete MACHINE_ID CHECKPOINT_ID
  backups create MACHINE_ID | list MACHINE_ID | restore MACHINE_ID BACKUP_ID [SOURCE_MACHINE_ID]
  nodes list
Environment: RUNSTEAD_API_KEY, RUNSTEAD_URL (Unix socket by default).
Legacy AGENT_RUNTIME_API_KEY and AGENT_RUNTIME_URL are fallback aliases.`)
}
func runRemote(args []string, out, errOut io.Writer) int {
	fail := func(e error) int { fmt.Fprintln(errOut, e); return 1 }
	if len(args) == 0 {
		remoteUsage(errOut)
		return 2
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		remoteUsage(out)
		return 0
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
			if e := printMachines(out); e != nil {
				return fail(e)
			}
			return 0
		}
		if action == "create" {
			if len(args) < 3 {
				return 2
			}
			request, key, err := createArguments(args[2:], errOut)
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			if err != nil {
				return fail(err)
			}
			if err := printRemote(out, "POST", "/v1/machines", request, key); err != nil {
				return fail(err)
			}
			return 0
		}
		if len(args) >= 3 && action == "resize-disk" {
			if len(args) != 4 {
				return 2
			}
			size, err := strconv.Atoi(args[3])
			if err != nil {
				return fail(err)
			}
			if err := printRemote(out, "PATCH", "/v1/machines/"+escape(args[2])+"/disk", api.ResizeDiskRequest{DiskGB: size}, ""); err != nil {
				return fail(err)
			}
			return 0
		}
		if len(args) < 3 {
			remoteUsage(errOut)
			return 2
		}
		path := "/v1/machines/" + escape(args[2])
		method, key := "POST", ""
		switch action {
		case "inspect", "operations":
			if len(args) != 3 {
				return 2
			}
			method = "GET"
			if action == "operations" {
				path += "/operations"
			}
		case "delete", "start", "stop", "restart":
			flags := flag.NewFlagSet("machines "+action, flag.ContinueOnError)
			flags.SetOutput(errOut)
			flags.StringVar(&key, "idempotency-key", "", "retry key for this operation")
			if err := flags.Parse(args[3:]); err == flag.ErrHelp {
				return 0
			} else if err != nil || flags.NArg() != 0 {
				return 2
			}
			if action == "delete" {
				method = "DELETE"
			} else {
				path += "/" + action
			}
		default:
			return 2
		}
		if e := printRemote(out, method, path, nil, key); e != nil {
			return fail(e)
		}
		return 0
	case "images":
		path := "/v1/images"
		if len(args) == 3 && args[1] == "inspect" {
			path += "/" + escape(args[2])
		} else if len(args) != 2 || args[1] != "list" {
			return 2
		}
		if err := printRemote(out, "GET", path, nil, ""); err != nil {
			return fail(err)
		}
		return 0
	case "usage":
		if len(args) != 1 {
			return 2
		}
		if err := printRemote(out, "GET", "/v1/usage", nil, ""); err != nil {
			return fail(err)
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
		if !security.ID(execution.ID) {
			return fail(errors.New("execution response has no valid ID"))
		}
		resp, e = remoteRequest("GET", path+"/executions/"+escape(execution.ID)+"/stream", nil, "")
		if e != nil {
			return fail(e)
		}
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 4096), protocol.MaxBody+1)
		scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				return i + 1, data[:i], nil
			}
			if atEOF && len(data) > 0 {
				return 0, nil, io.ErrUnexpectedEOF
			}
			return 0, nil, nil
		})
		exit := 0
		finished := false
		for scanner.Scan() {
			event, e := protocol.DecodeExecutionEvent(scanner.Bytes())
			if e != nil {
				return fail(e)
			}
			if _, e = fmt.Fprint(out, event.Stdout); e != nil {
				return fail(e)
			}
			if _, e = fmt.Fprint(errOut, event.Stderr); e != nil {
				return fail(e)
			}
			if event.Type == "exit" {
				exit = *event.ExitCode
				finished = true
				break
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
			written, e := io.Copy(f, io.LimitReader(resp.Body, (8<<20)+1))
			ce := f.Close()
			if e != nil {
				_ = os.Remove(args[4])
				return fail(e)
			}
			if ce != nil {
				_ = os.Remove(args[4])
				return fail(ce)
			}
			if written > 8<<20 {
				_ = os.Remove(args[4])
				return fail(errors.New("download exceeds 8 MiB"))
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
		case "delete":
			if args[0] != "checkpoints" || len(args) != 4 {
				return 2
			}
			method = "DELETE"
			path += "/" + escape(args[3])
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

func createArguments(args []string, errOut io.Writer) (api.CreateRequest, string, error) {
	request := api.CreateRequest{Template: args[0], Persistence: true, Resources: api.Resources{CPU: 1, MemoryMB: 512, DiskGB: 1}}
	args = args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if len(args) < 3 {
			return request, "", errors.New("provide CPU, memory and disk together")
		}
		for i, value := range []*int{&request.Resources.CPU, &request.Resources.MemoryMB, &request.Resources.DiskGB} {
			number, err := strconv.Atoi(args[i])
			if err != nil {
				return request, "", err
			}
			*value = number
		}
		args = args[3:]
	}
	var key string
	flags := flag.NewFlagSet("machines create", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.StringVar(&key, "idempotency-key", "", "retry key for creation")
	flags.BoolVar(&request.DiscardDiskOnStop, "discard-disk-on-stop", false, "recreate the root disk after a stop")
	flags.Func("port", "operator-approved protocol:host:guest publication", func(value string) error {
		fields := strings.Split(value, ":")
		if len(fields) != 3 {
			return errors.New("port syntax is protocol:host:guest")
		}
		host, hostErr := strconv.Atoi(fields[1])
		guest, guestErr := strconv.Atoi(fields[2])
		if hostErr != nil || guestErr != nil {
			return errors.New("port numbers must be integers")
		}
		request.Ports = append(request.Ports, api.PublishedPort{Protocol: fields[0], HostPort: host, GuestPort: guest})
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return request, "", err
	}
	if flags.NArg() != 0 {
		return request, "", errors.New("unexpected create argument")
	}
	request.Persistence = !request.DiscardDiskOnStop
	if key == "" {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return request, "", err
		}
		key = hex.EncodeToString(nonce[:])
	}
	return request, key, nil
}
