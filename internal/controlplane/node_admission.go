package controlplane

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// This bounded digest set only admits a node request to its reserved lane.
// Every admitted request still checks current credentials/enabled state in its
// authoritative SQL operation. A stale entry never grants authorization.
type nodeAdmission struct {
	mu         sync.RWMutex
	digests    map[string]string
	generation uint64
}

const nodeAdmissionLimit = 10000

func (g *nodeAdmission) eligible(id, digest string) bool {
	g.mu.RLock()
	expected := g.digests[id]
	g.mu.RUnlock()
	return len(expected) == 64 && subtle.ConstantTimeCompare([]byte(expected), []byte(digest)) == 1
}

func (g *nodeAdmission) update(id, digest string, enabled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.digests == nil {
		g.digests = make(map[string]string)
	}
	if enabled && (g.digests[id] != "" || len(g.digests) < nodeAdmissionLimit) {
		g.digests[id] = digest
	} else {
		delete(g.digests, id)
	}
	g.generation++
}

func (s *Server) refreshNodeAdmission(ctx context.Context) error {
	s.nodeAdmission.mu.RLock()
	generation := s.nodeAdmission.generation
	s.nodeAdmission.mu.RUnlock()
	raw, err := s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(n),'[]'::jsonb) FROM (
 SELECT id,token_sha256 AS digest FROM nodes WHERE enabled AND token_sha256 IS NOT NULL ORDER BY id LIMIT 10001
 ) n;`, nil)
	if err != nil {
		return err
	}
	var nodes []struct{ ID, Digest string }
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return err
	}
	if len(nodes) > nodeAdmissionLimit {
		return errors.New("node admission capacity exceeded")
	}
	digests := make(map[string]string, len(nodes))
	for _, node := range nodes {
		digests[node.ID] = node.Digest
	}
	s.nodeAdmission.mu.Lock()
	defer s.nodeAdmission.mu.Unlock()
	if generation == s.nodeAdmission.generation {
		s.nodeAdmission.digests = digests
		s.nodeAdmission.generation++
	}
	return nil
}

// StartAdmission runs once before serving requests. Enrollment/rotation update
// the local prefilter immediately; other replicas refresh on the configured interval.
func (s *Server) StartAdmission(ctx context.Context) {
	refresh := func() {
		if err := s.refreshNodeAdmission(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("node admission refresh failed", "error", err)
		}
	}
	refresh()
	go func() {
		interval := 5 * time.Second
		if s.Capacity.NodeRefreshIntervalSecs > 0 {
			interval = time.Duration(s.Capacity.NodeRefreshIntervalSecs) * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh()
			}
		}
	}()
}
