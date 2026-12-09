// Package jobs manages long-running laboratory jobs and fans their events out
// to Server-Sent Event subscribers.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

// Job mirrors docs/API.md Job.
type Job struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Progress   float64    `json:"progress"`
	Error      string     `json:"error,omitempty"`
	ResultID   string     `json:"resultId,omitempty"`
	Params     any        `json:"params"`
}

// Event is one SSE message.
type Event struct {
	Type string `json:"type"` // progress | metric | log | done | error
	Data any    `json:"data"`
}

type entry struct {
	job     Job
	cancel  context.CancelFunc
	history []Event
	subs    map[chan Event]struct{}
}

// Manager runs jobs.
type Manager struct {
	mu      sync.Mutex
	jobs    map[string]*entry
	running int
	limit   int
}

// NewManager allows `limit` concurrent jobs.
func NewManager(limit int) *Manager { return &Manager{jobs: map[string]*entry{}, limit: limit} }

// NewID returns a random identifier.
func NewID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var ErrBusy = errors.New("too many running laboratory jobs; try again shortly")

// Reporter lets a job publish events.
type Reporter struct {
	m  *Manager
	id string
}

func (r Reporter) Emit(typ string, data any) { r.m.publish(r.id, Event{Type: typ, Data: data}) }
func (r Reporter) Progress(p float64) {
	r.m.mu.Lock()
	if e, ok := r.m.jobs[r.id]; ok {
		e.job.Progress = p
	}
	r.m.mu.Unlock()
	r.Emit("progress", map[string]float64{"progress": p})
}

// Func is a job body. It returns the stored result id.
type Func func(ctx context.Context, rep Reporter) (string, error)

// Start launches fn as a job.
func (m *Manager) Start(kind string, params any, timeout time.Duration, fn Func) (Job, error) {
	m.mu.Lock()
	if m.running >= m.limit {
		m.mu.Unlock()
		return Job{}, ErrBusy
	}
	m.running++
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	now := time.Now().UTC()
	e := &entry{job: Job{ID: NewID(), Kind: kind, Status: "running", CreatedAt: now, StartedAt: &now, Params: params}, cancel: cancel, subs: map[chan Event]struct{}{}}
	m.jobs[e.job.ID] = e
	m.gc()
	j := e.job
	m.mu.Unlock()
	go func() {
		defer cancel()
		rid, err := fn(ctx, Reporter{m: m, id: j.ID})
		m.mu.Lock()
		m.running--
		fin := time.Now().UTC()
		e.job.FinishedAt = &fin
		switch {
		case errors.Is(ctx.Err(), context.Canceled) && e.job.Status == "cancelled":
		case err != nil:
			e.job.Status, e.job.Error = "failed", err.Error()
		default:
			e.job.Status, e.job.ResultID, e.job.Progress = "completed", rid, 1
		}
		final := e.job
		m.mu.Unlock()
		if final.Status == "completed" {
			m.publish(j.ID, Event{Type: "done", Data: final})
		} else {
			m.publish(j.ID, Event{Type: "error", Data: final})
		}
		m.closeSubs(j.ID)
	}()
	return j, nil
}

func (m *Manager) gc() {
	if len(m.jobs) < 500 {
		return
	}
	type kv struct {
		id string
		t  time.Time
	}
	var done []kv
	for id, e := range m.jobs {
		if e.job.FinishedAt != nil {
			done = append(done, kv{id, *e.job.FinishedAt})
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].t.Before(done[j].t) })
	for _, d := range done[:len(done)/2] {
		delete(m.jobs, d.id)
	}
}

func (m *Manager) publish(id string, ev Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return
	}
	if len(e.history) < 5000 {
		e.history = append(e.history, ev)
	}
	for ch := range e.subs {
		select {
		case ch <- ev:
		default: // slow subscriber: drop rather than block the experiment
		}
	}
}

func (m *Manager) closeSubs(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.jobs[id]; ok {
		for ch := range e.subs {
			close(ch)
		}
		e.subs = map[chan Event]struct{}{}
	}
}

// Subscribe returns past events plus a channel of new ones (closed at the end).
func (m *Manager) Subscribe(id string) ([]Event, <-chan Event, func(), bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return nil, nil, nil, false
	}
	hist := append([]Event(nil), e.history...)
	ch := make(chan Event, 256)
	if e.job.FinishedAt != nil {
		close(ch)
		return hist, ch, func() {}, true
	}
	e.subs[ch] = struct{}{}
	return hist, ch, func() {
		m.mu.Lock()
		if _, ok := e.subs[ch]; ok {
			delete(e.subs, ch)
			close(ch)
		}
		m.mu.Unlock()
	}, true
}

// Get returns a job.
func (m *Manager) Get(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	return e.job, true
}

// List returns jobs newest first.
func (m *Manager) List() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, 0, len(m.jobs))
	for _, e := range m.jobs {
		out = append(out, e.job)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// Cancel stops a running job.
func (m *Manager) Cancel(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	if e.job.FinishedAt == nil {
		e.job.Status = "cancelled"
		e.cancel()
	}
	return e.job, true
}
