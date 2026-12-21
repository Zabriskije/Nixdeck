// Package watch hands values to whoever watches them: the latest of one, or a feed of events.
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

// Feed hands each watcher what is published while it watches, nothing from before, until its
// context ends. A watcher that falls behind loses what does not fit. The zero value is ready.
type Feed[T any] struct {
	mu       sync.Mutex
	watchers map[chan T]struct{}
}

// feedRoom is how many a watcher may fall behind.
const feedRoom = 8

// Watch adds a watcher until ctx ends.
func (f *Feed[T]) Watch(ctx context.Context) <-chan T {
	w := make(chan T, feedRoom)
	f.mu.Lock()
	if f.watchers == nil {
		f.watchers = map[chan T]struct{}{}
	}
	f.watchers[w] = struct{}{}
	f.mu.Unlock()
	context.AfterFunc(ctx, func() {
		f.mu.Lock()
		delete(f.watchers, w)
		f.mu.Unlock()
	})
	return w
}

// Publish hands v to the watchers.
func (f *Feed[T]) Publish(v T) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for w := range f.watchers {
		select {
		case w <- v:
		default:
		}
	}
}
