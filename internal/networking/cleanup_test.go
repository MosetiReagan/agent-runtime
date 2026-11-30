package networking

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestCleanupEvictsPublishedAndGuestConnections(t *testing.T) {
	guest := "172.30.0.6"
	type flow struct{ originalSource, replySource string }
	flows := []flow{{guest, "11.254.231.10"}, {"11.254.231.20", guest}, {"11.254.231.20", "172.30.0.10"}}
	var directions []string
	execute := func(_ context.Context, input, name string, args ...string) ([]byte, error) {
		if input != "" || name != "conntrack" || len(args) != 5 || !reflect.DeepEqual(args[:3], []string{"-D", "-f", "ipv4"}) || args[4] != guest {
			t.Fatalf("unsafe conntrack selection: %s %v", name, args)
		}
		direction := args[3]
		directions = append(directions, direction)
		var kept []flow
		for _, f := range flows {
			if direction == "--orig-src" && f.originalSource == guest || direction == "--reply-src" && f.replySource == guest {
				continue
			}
			kept = append(kept, f)
		}
		flows = kept
		return nil, nil
	}
	if err := evictGuestConnections(context.Background(), guest, execute); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(directions, []string{"--orig-src", "--reply-src"}) || !reflect.DeepEqual(flows, []flow{{"11.254.231.20", "172.30.0.10"}}) {
		t.Fatalf("owned connections remain or another guest was affected: directions=%v flows=%v", directions, flows)
	}
}

func TestCleanupDoesNotIgnorePublishedConnectionEvictionFailure(t *testing.T) {
	failure := errors.New("fixture conntrack deletion denied")
	execute := func(_ context.Context, _ string, _ string, args ...string) ([]byte, error) {
		if args[3] == "--reply-src" {
			return nil, failure
		}
		return nil, nil
	}
	if err := evictGuestConnections(context.Background(), "172.30.0.6", execute); !errors.Is(err, failure) {
		t.Fatalf("cleanup suppressed failure: %v", err)
	}
}
