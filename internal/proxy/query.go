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

type queryState struct {
	mu   sync.Mutex
	data queryStateData
}

func (qs *queryState) begin(query string) {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	qs.data.start = time.Now()
	qs.data.query = query
}

func (qs *queryState) fail() {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	qs.data.failed = true
}

func (qs *queryState) finish() queryStateData {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	data := qs.data
	qs.data = queryStateData{}

	return data
}

func (qs *queryState) isIdle() bool {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	return qs.data.start.IsZero()
}
