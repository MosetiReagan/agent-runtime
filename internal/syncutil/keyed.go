package syncutil

import (
	"context"
	"sync"
)

// Keyed serializes work on one object without serializing unrelated objects.
type Keyed struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	busy chan struct{}
	refs int
}

func (k *Keyed) reference(key string) *entry {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.entries == nil {
		k.entries = make(map[string]*entry)
	}
	e := k.entries[key]
	if e == nil {
		e = &entry{busy: make(chan struct{}, 1)}
		k.entries[key] = e
	}
	e.refs++
	return e
}

func (k *Keyed) put(key string, e *entry) {
	k.mu.Lock()
	defer k.mu.Unlock()
	e.refs--
	if e.refs == 0 {
		delete(k.entries, key)
	}
}

func (k *Keyed) Lock(ctx context.Context, key string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e := k.reference(key)
	select {
	case e.busy <- struct{}{}:
		return func() { <-e.busy; k.put(key, e) }, nil
	case <-ctx.Done():
		k.put(key, e)
		return nil, ctx.Err()
	}
}

func (k *Keyed) TryLock(key string) (func(), bool) {
	e := k.reference(key)
	select {
	case e.busy <- struct{}{}:
		return func() { <-e.busy; k.put(key, e) }, true
	default:
		k.put(key, e)
		return nil, false
	}
}
