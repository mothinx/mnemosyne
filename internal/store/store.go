// Package store persists documents in Postgres and searches them with BM25
// (ParadeDB pg_search). The engine-specific SQL lives in the migrations and
// in Search; everything else is plain Postgres.
package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Document is a stored record.
type Document struct {
	ID           int64             `json:"id"`
	Source       string            `json:"source"`
	Collection   string            `json:"collection"`
	ExternalID   string            `json:"external_id"`
	ContentHash  string            `json:"-"`
	Title        string            `json:"title"`
	Summary      string            `json:"summary"`
	Keywords     []string          `json:"keywords"`
	Raw          string            `json:"raw,omitempty"`
	URI          string            `json:"uri"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	OccurredAt   *time.Time        `json:"occurred_at,omitempty"`
	SummaryModel string            `json:"-"`
}

// Hit is a search result: a document without its raw text, with its score.
type Hit struct {
	Document
	Score float64 `json:"score"`
}

var ErrNotFound = errors.New("document not found")

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, url string) (*Store, error) {
	if url == "" {
		return nil, errors.New("no database URL: set [database].url or MNEMO_DATABASE_URL")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unreachable: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// Migrate applies the embedded migrations not yet recorded, in name order.
func (s *Store) Migrate(ctx context.Context) ([]string, error) {
	if _, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return nil, err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var applied []string
	for _, name := range names {
		var done bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
			return applied, err
		}
		if done {
			continue
		}
		sql, err := migrations.ReadFile(name)
		if err != nil {
			return applied, err
		}
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return applied, err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx)
			return applied, fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			tx.Rollback(ctx)
			return applied, err
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, err
		}
		applied = append(applied, name)
	}
	return applied, nil
}

// Hashes returns external_id -> content_hash for one source instance.
func (s *Store) Hashes(ctx context.Context, source, collection string) (map[string]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT external_id, content_hash FROM documents WHERE source = $1 AND collection = $2`,
		source, collection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, h string
		if err := rows.Scan(&id, &h); err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, rows.Err()
}

// Upsert inserts the document, or replaces the one with the same
// (source, collection, external_id).
func (s *Store) Upsert(ctx context.Context, d Document) error {
	meta, err := json.Marshal(d.Metadata)
	if err != nil {
		return err
	}
	if d.Keywords == nil {
		d.Keywords = []string{}
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO documents (source, collection, external_id, content_hash, title, summary,
			keywords, search_text, raw, uri, metadata, occurred_at, summary_model)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (source, collection, external_id) DO UPDATE SET
			content_hash = EXCLUDED.content_hash, title = EXCLUDED.title, summary = EXCLUDED.summary,
			keywords = EXCLUDED.keywords, search_text = EXCLUDED.search_text, raw = EXCLUDED.raw,
			uri = EXCLUDED.uri, metadata = EXCLUDED.metadata, occurred_at = EXCLUDED.occurred_at,
			summary_model = EXCLUDED.summary_model, updated_at = now()`,
		d.Source, d.Collection, d.ExternalID, d.ContentHash, d.Title, d.Summary,
		d.Keywords, SearchText(d), d.Raw, d.URI, meta, d.OccurredAt, d.SummaryModel)
	return err
}

// SearchText is the only text the BM25 index sees.
func SearchText(d Document) string {
	return d.Title + "\n" + d.Summary + "\n" + strings.Join(d.Keywords, ", ")
}

// Search ranks documents by BM25 against the free-text query. Any token may
// match; source and collection are optional filters.
func (s *Store) Search(ctx context.Context, query, source, collection string, limit int) ([]Hit, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, source, collection, external_id, title, summary, keywords, uri, metadata,
			occurred_at, pdb.score(id)
		FROM documents
		WHERE search_text ||| $1
			AND ($2 = '' OR source = $2)
			AND ($3 = '' OR collection = $3)
		ORDER BY pdb.score(id) DESC, id ASC
		LIMIT $4`, query, source, collection, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		var meta []byte
		if err := rows.Scan(&h.ID, &h.Source, &h.Collection, &h.ExternalID, &h.Title, &h.Summary,
			&h.Keywords, &h.URI, &meta, &h.OccurredAt, &h.Score); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(meta, &h.Metadata)
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// Get returns one document with its raw text.
func (s *Store) Get(ctx context.Context, id int64) (Document, error) {
	var d Document
	var meta []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, source, collection, external_id, title, summary, keywords, raw, uri, metadata, occurred_at
		FROM documents WHERE id = $1`, id).Scan(&d.ID, &d.Source, &d.Collection, &d.ExternalID,
		&d.Title, &d.Summary, &d.Keywords, &d.Raw, &d.URI, &meta, &d.OccurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	_ = json.Unmarshal(meta, &d.Metadata)
	return d, nil
}

// Count is the number of documents of one source instance.
type Count struct {
	Source, Collection string
	Documents          int
	Latest             *time.Time
}

func (s *Store) Counts(ctx context.Context) ([]Count, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT source, collection, count(*), max(updated_at)
		FROM documents GROUP BY source, collection ORDER BY source, collection`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Count
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Source, &c.Collection, &c.Documents, &c.Latest); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
