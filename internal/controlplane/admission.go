package controlplane

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type sourceBucket struct {
	tokens float64
	at     time.Time
}

type admissionLane struct {
	slots     chan struct{}
	mu        sync.Mutex
	sources   map[string]sourceBucket
	rejected  atomic.Uint64
	lastSweep time.Time
}

// Admission rejects excess work without a waiting queue. Source maps and
// database pools have fixed upper bounds; tenant traffic cannot borrow node or
// administration capacity. Forwarding headers are ignored by default.
type Admission struct {
	lanes   [3]admissionLane
	proxies []netip.Prefix
}

func NewAdmission(trustedProxies []string) (*Admission, error) {
	a := &Admission{}
	for _, raw := range trustedProxies {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR")
		}
		a.proxies = append(a.proxies, prefix)
	}
	for i := range a.lanes {
		a.lanes[i].slots = make(chan struct{}, classLimits[i])
		a.lanes[i].sources = make(map[string]sourceBucket)
	}
	return a, nil
}

func (a *Admission) trusted(address netip.Addr) bool {
	for _, prefix := range a.proxies {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func (a *Admission) source(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return "local"
	}
	address = address.Unmap()
	forwarded := r.Header.Get("X-Forwarded-For")
	if a.trusted(address) && len(forwarded) <= 1024 {
		parts := strings.Split(forwarded, ",")
		if len(parts) <= 8 {
			for i := len(parts) - 1; i >= 0 && a.trusted(address); i-- {
				next, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
				if err != nil {
					break
				}
				address = next.Unmap()
			}
		}
	}
	return address.String()
}

func (a *Admission) enter(r *http.Request, class trafficClass) (func(), int) {
	lane := &a.lanes[class]
	now := time.Now()
	source := a.source(r)
	rate, burst := 10.0, 40.0
	if class == nodeTraffic {
		rate, burst = 100, 400
	} else if class == adminTraffic {
		rate, burst = 20, 100
	}
	lane.mu.Lock()
	bucket, exists := lane.sources[source]
	if !exists {
		if len(lane.sources) >= 4096 && now.Sub(lane.lastSweep) > time.Second {
			lane.lastSweep = now
			for key, value := range lane.sources {
				if now.Sub(value.at) > time.Minute {
					delete(lane.sources, key)
				}
			}
		}
		bucket = sourceBucket{tokens: burst, at: now}
	} else {
		bucket.tokens = min(burst, bucket.tokens+now.Sub(bucket.at).Seconds()*rate)
	}
	allowed := (exists || len(lane.sources) < 4096) && bucket.tokens >= 1
	if allowed {
		bucket.tokens--
		bucket.at = now
		lane.sources[source] = bucket
	}
	lane.mu.Unlock()
	if !allowed {
		lane.rejected.Add(1)
		return nil, http.StatusTooManyRequests
	}
	select {
	case lane.slots <- struct{}{}:
		return func() { <-lane.slots }, 0
	default:
		lane.rejected.Add(1)
		return nil, http.StatusServiceUnavailable
	}
}

func (a *Admission) writeMetrics(w io.Writer) {
	for class := range a.lanes {
		lane := &a.lanes[class]
		fmt.Fprintf(w, "runstead_admission_rejected_total{class=%q} %d\nrunstead_admission_inflight{class=%q} %d\n",
			classNames[class], lane.rejected.Load(), classNames[class], len(lane.slots))
	}
}
