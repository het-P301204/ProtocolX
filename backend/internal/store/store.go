// Package store persists ProtocolX results. PostgreSQL is used when
// PX_DATABASE_URL is set; otherwise an in-memory store is used and reported
// as such in /api/health (data is lost on restart).
package store

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Collections.
const (
	Assessments = "assessments"
	Bench       = "bench"
	Sessions    = "sessions"
	NetSim      = "netsim"
	ECH         = "ech"
	Migration   = "migration"
	Congestion  = "congestion"
	Settings    = "settings"
)

var ErrNotFound = errors.New("not found")

// Record is a stored document.
type Record struct {
	ID        string          `json:"id"`
	CreatedAt time.Time       `json:"createdAt"`
	Demo      bool            `json:"demo"`
	Doc       json.RawMessage `json:"doc"`
}

// Store is the persistence interface.
type Store interface {
	Put(ctx context.Context, coll, id string, demo bool, doc any) error
	Get(ctx context.Context, coll, id string, out any) error
	List(ctx context.Context, coll string, limit int) ([]Record, error)
	DeleteDemo(ctx context.Context) (int, error)
	Kind() string
	Ping(ctx context.Context) error
	Close()
}

// ---- memory ----

type memory struct {
	mu   sync.RWMutex
	data map[string]map[string]Record
}

// NewMemory returns an in-memory store capped at 2000 records per collection.
func NewMemory() Store { return &memory{data: map[string]map[string]Record{}} }

func (m *memory) Put(_ context.Context, coll, id string, demo bool, doc any) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.data[coll]
	if c == nil {
		c = map[string]Record{}
		m.data[coll] = c
	}
	created := time.Now().UTC()
	if old, ok := c[id]; ok {
		created = old.CreatedAt
	}
	c[id] = Record{ID: id, CreatedAt: created, Demo: demo, Doc: b}
	if len(c) > 2000 {
		var oldest string
		var ot time.Time
		for k, r := range c {
			if oldest == "" || r.CreatedAt.Before(ot) {
				oldest, ot = k, r.CreatedAt
			}
		}
		delete(c, oldest)
	}
	return nil
}

func (m *memory) Get(_ context.Context, coll, id string, out any) error {
	m.mu.RLock()
	r, ok := m.data[coll][id]
	m.mu.RUnlock()
	if !ok {
		return ErrNotFound
	}
	return json.Unmarshal(r.Doc, out)
}

func (m *memory) List(_ context.Context, coll string, limit int) ([]Record, error) {
	m.mu.RLock()
	out := make([]Record, 0, len(m.data[coll]))
	for _, r := range m.data[coll] {
		out = append(out, r)
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memory) DeleteDemo(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, c := range m.data {
		for k, r := range c {
			if r.Demo {
				delete(c, k)
				n++
			}
		}
	}
	return n, nil
}

func (m *memory) Kind() string               { return "memory" }
func (m *memory) Ping(context.Context) error { return nil }
func (m *memory) Close()                     {}

// ---- postgres ----

type pg struct{ pool *pgxpool.Pool }

const schema = `
CREATE TABLE IF NOT EXISTS px_documents (
  coll       TEXT        NOT NULL,
  id         TEXT        NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  demo       BOOLEAN     NOT NULL DEFAULT false,
  doc        JSONB       NOT NULL,
  PRIMARY KEY (coll, id)
);
CREATE INDEX IF NOT EXISTS px_documents_coll_created ON px_documents (coll, created_at DESC);
`

// NewPostgres connects and migrates.
func NewPostgres(ctx context.Context, url string) (Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for i := 0; i < 30; i++ { // wait for the database container
		if lastErr = pool.Ping(ctx); lastErr == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if lastErr != nil {
		pool.Close()
		return nil, lastErr
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, err
	}
	return &pg{pool: pool}, nil
}

func (p *pg) Put(ctx context.Context, coll, id string, demo bool, doc any) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `INSERT INTO px_documents (coll,id,demo,doc) VALUES ($1,$2,$3,$4)
		ON CONFLICT (coll,id) DO UPDATE SET doc = EXCLUDED.doc, demo = EXCLUDED.demo`, coll, id, demo, b)
	return err
}

func (p *pg) Get(ctx context.Context, coll, id string, out any) error {
	var b []byte
	err := p.pool.QueryRow(ctx, `SELECT doc FROM px_documents WHERE coll=$1 AND id=$2`, coll, id).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func (p *pg) List(ctx context.Context, coll string, limit int) ([]Record, error) {
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	rows, err := p.pool.Query(ctx, `SELECT id, created_at, demo, doc FROM px_documents WHERE coll=$1 ORDER BY created_at DESC LIMIT $2`, coll, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		var b []byte
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.Demo, &b); err != nil {
			return nil, err
		}
		r.Doc = b
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *pg) DeleteDemo(ctx context.Context) (int, error) {
	t, err := p.pool.Exec(ctx, `DELETE FROM px_documents WHERE demo`)
	return int(t.RowsAffected()), err
}

func (p *pg) Kind() string                   { return "postgres" }
func (p *pg) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
func (p *pg) Close()                         { p.pool.Close() }
