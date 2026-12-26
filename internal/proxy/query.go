package proxy

import (
	"sync"
	"time"
)

type queryStateData struct {
	query  string
	start  time.Time
	failed bool
}

// queryState tracks the query running on one connection.
// It is shared by both relay goroutines and the shutdown watcher, so every access takes the lock.
type queryState struct {
	mu   sync.Mutex
	data queryStateData
}

// begin is called when the client sends Q.
func (qs *queryState) begin(query string) {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	qs.data.query = query
	qs.data.start = time.Now()
}

// fail is called when the server sends E.
func (qs *queryState) fail() {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	qs.data.failed = true
}

// finish is called when the server sends Z. It returns the finished query and resets the state.
func (qs *queryState) finish() queryStateData {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	finished := qs.data
	qs.data = queryStateData{}

	return finished
}

// isIdle reports whether no query is running.
func (qs *queryState) isIdle() bool {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	return qs.data.start.IsZero()
}
