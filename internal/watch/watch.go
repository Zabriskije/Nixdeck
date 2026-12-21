// Package watch hands the latest of a value to whoever watches it.
package watch

import (
	"context"
	"sync"
)

// Latest hands each watcher the latest value at once, when there is one, then each new one, until
// its context ends. A watcher that falls behind gets only the newest. The zero value is ready.
type Latest[T any] struct {
	mu       sync.Mutex
	latest   T
	has      bool
	watchers map[chan T]struct{}
}

// Watch adds a watcher until ctx ends.
func (l *Latest[T]) Watch(ctx context.Context) <-chan T {
	w := make(chan T, 1)
	l.mu.Lock()
	if l.has {
		w <- l.latest
	}
	if l.watchers == nil {
		l.watchers = map[chan T]struct{}{}
	}
	l.watchers[w] = struct{}{}
	l.mu.Unlock()
	context.AfterFunc(ctx, func() {
		l.mu.Lock()
		delete(l.watchers, w)
		l.mu.Unlock()
	})
	return w
}

// Publish makes v the latest and hands it to the watchers.
func (l *Latest[T]) Publish(v T) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.latest, l.has = v, true
	for w := range l.watchers {
		select {
		case <-w:
		default:
		}
		w <- v
	}
}

// Watchers is how many watch now.
func (l *Latest[T]) Watchers() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.watchers)
}
