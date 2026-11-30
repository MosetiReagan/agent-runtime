package observability

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type TraceConfig struct {
	Endpoint string `json:"endpoint"`
	Service  string `json:"service"`
	Sample   int    `json:"sample_per_thousand"`
}

type Trace struct {
	endpoint string
	service  string
	sample   uint64
	sequence atomic.Uint64
	dropped  atomic.Uint64
	queue    chan span
	client   *http.Client
}

type traceValue struct {
	StringValue string `json:"stringValue"`
}

type attribute struct {
	Key   string     `json:"key"`
	Value traceValue `json:"value"`
}

type span struct {
	TraceID      string      `json:"traceId"`
	SpanID       string      `json:"spanId"`
	ParentSpanID string      `json:"parentSpanId,omitempty"`
	Name         string      `json:"name"`
	Kind         int         `json:"kind"`
	Start        string      `json:"startTimeUnixNano"`
	End          string      `json:"endTimeUnixNano"`
	Attributes   []attribute `json:"attributes,omitempty"`
	Status       struct {
		Code int `json:"code"`
	} `json:"status"`
}

func NewTrace(c TraceConfig) (*Trace, error) {
	address, err := url.Parse(c.Endpoint)
	if err != nil || address.Hostname() == "" || address.User != nil || address.RawQuery != "" ||
		address.Fragment != "" || (address.Path != "" && address.Path != "/v1/traces") {
		return nil, errors.New("invalid OTLP HTTP trace endpoint")
	}
	host := address.Hostname()
	if address.Scheme != "https" &&
		(address.Scheme != "http" || (host != "localhost" && host != "127.0.0.1" && host != "::1")) {
		return nil, errors.New("remote OTLP endpoint requires HTTPS")
	}
	if len(c.Service) < 1 || len(c.Service) > 128 || c.Sample < 1 || c.Sample > 1000 {
		return nil, errors.New("invalid OTLP service name or sampling rate")
	}
	address.Path = "/v1/traces"
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Trace{endpoint: address.String(), service: c.Service, sample: uint64(c.Sample), queue: make(chan span, 256),
		client: &http.Client{Transport: transport, Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (t *Trace) Dropped() uint64 { return t.dropped.Load() }

func randomHex(size int) string {
	id := make([]byte, size)
	if _, err := rand.Read(id); err != nil {
		return ""
	}
	return hex.EncodeToString(id)
}

func traceParent(header string) (string, string) {
	fields := strings.Split(header, "-")
	if len(fields) != 4 || fields[0] != "00" || len(fields[1]) != 32 || len(fields[2]) != 16 || len(fields[3]) != 2 {
		return "", ""
	}
	for _, field := range fields[1:] {
		if _, err := hex.DecodeString(field); err != nil {
			return "", ""
		}
	}
	if fields[1] == strings.Repeat("0", 32) || fields[2] == strings.Repeat("0", 16) {
		return "", ""
	}
	return fields[1], fields[2]
}

func route(path string) string {
	switch path {
	case "/v1/health", "/v1/version", "/v1/nodes", "/v1/machines", "/v1/images", "/v1/organization", "/v1/usage", "/metrics", "/admin":
		return path
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 3 && parts[0] == "v1" && parts[1] == "machines" {
		base := "/v1/machines/{id}"
		if len(parts) > 3 {
			switch parts[3] {
			case "start", "stop", "restart", "disk", "exec", "operations", "files", "executions", "checkpoints", "backups":
				base += "/" + parts[3]
			}
		}
		return base
	}
	return "other"
}

func (t *Trace) HTTP(r *http.Request, status int, start, end time.Time) {
	trace, parent := traceParent(r.Header.Get("traceparent"))
	t.record(r.Method+" "+route(r.URL.Path), 2, trace, parent, status >= 500, start, end,
		attribute{Key: "http.request.method", Value: traceValue{r.Method}},
		attribute{Key: "http.route", Value: traceValue{route(r.URL.Path)}},
		attribute{Key: "http.response.status_code", Value: traceValue{strconv.Itoa(status)}})
}

func (t *Trace) Lifecycle(action string, failed bool, start, end time.Time) {
	t.record("machine."+action, 1, "", "", failed, start, end,
		attribute{Key: "runtime.operation", Value: traceValue{action}})
}

func (t *Trace) record(name string, kind int, trace, parent string, failed bool, start, end time.Time, attributes ...attribute) {
	if t.sequence.Add(1)*613%1000 >= t.sample {
		return
	}
	if trace == "" {
		trace = randomHex(16)
	}
	entry := span{TraceID: trace, SpanID: randomHex(8), ParentSpanID: parent, Name: name, Kind: kind,
		Start: strconv.FormatInt(start.UnixNano(), 10), End: strconv.FormatInt(end.UnixNano(), 10), Attributes: attributes}
	if entry.TraceID == "" || entry.SpanID == "" {
		t.dropped.Add(1)
		return
	}
	if failed {
		entry.Status.Code = 2
	}
	select {
	case t.queue <- entry:
	default:
		t.dropped.Add(1)
	}
}

func (t *Trace) Run(ctx context.Context) {
	defer t.client.CloseIdleConnections()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			batch := make([]span, 0, 64)
		drain:
			for len(batch) < cap(batch) {
				select {
				case value := <-t.queue:
					batch = append(batch, value)
				default:
					break drain
				}
			}
			if len(batch) > 0 && t.send(ctx, batch) != nil {
				t.dropped.Add(uint64(len(batch)))
			}
		}
	}
}

func (t *Trace) send(ctx context.Context, entries []span) error {
	payload := map[string]any{"resourceSpans": []any{map[string]any{
		"resource":   map[string]any{"attributes": []attribute{{Key: "service.name", Value: traceValue{t.service}}}},
		"scopeSpans": []any{map[string]any{"scope": map[string]string{"name": "agent-runtime"}, "spans": entries}},
	}}}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := t.client.Do(request)
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		return errors.New("OTLP HTTP export failed")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(body) > 64<<10 {
		return errors.New("OTLP HTTP response is unreadable or oversized")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(body, &result); err != nil {
		return errors.New("OTLP HTTP response is invalid JSON")
	}
	if raw := result["partialSuccess"]; len(raw) > 0 && string(raw) != "null" {
		var partial map[string]json.RawMessage
		if err := json.Unmarshal(raw, &partial); err != nil {
			return errors.New("OTLP partial-success response is invalid")
		}
		var rejected bool
		if count := partial["rejectedSpans"]; len(count) > 0 && string(count) != "null" {
			var number uint64
			if err := json.Unmarshal(count, &number); err != nil {
				var encoded string
				if stringErr := json.Unmarshal(count, &encoded); stringErr != nil {
					return errors.New("OTLP partial-success response has an invalid rejected-span count")
				}
				number, err = strconv.ParseUint(encoded, 10, 64)
				if err != nil {
					return errors.New("OTLP partial-success response has an invalid rejected-span count")
				}
			}
			rejected = number > 0
		}
		var message string
		if rawMessage := partial["errorMessage"]; len(rawMessage) > 0 {
			if err := json.Unmarshal(rawMessage, &message); err != nil {
				return errors.New("OTLP partial-success response has an invalid error message")
			}
		}
		if rejected || message != "" {
			return errors.New("OTLP collector partially rejected exported spans")
		}
	}
	return nil
}
