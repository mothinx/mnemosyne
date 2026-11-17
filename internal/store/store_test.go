package store

import (
	"context"
	"errors"
	"os"
	"testing"
)

// TestStoreAgainstParadeDB needs a throwaway ParadeDB database:
//
//	MNEMO_TEST_DATABASE_URL=postgres://... go test ./internal/store
//
// It drops and recreates the documents table.
func TestStoreAgainstParadeDB(t *testing.T) {
	url := os.Getenv("MNEMO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MNEMO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.pool.Exec(ctx, `DROP TABLE IF EXISTS documents, schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if applied, err := s.Migrate(ctx); err != nil || len(applied) == 0 {
		t.Fatalf("migrate: %v, %v", applied, err)
	}
	if applied, err := s.Migrate(ctx); err != nil || len(applied) != 0 {
		t.Fatalf("second migrate should be a no-op: %v, %v", applied, err)
	}

	docs := []Document{
		{Source: "obsidian", Collection: "thot", ExternalID: "vmc.md", ContentHash: "h1",
			Title: "Entretien de la VMC", Summary: "Changer les filtres de la ventilation en janvier.",
			Keywords: []string{"VMC", "filtre", "Aldes"}, Raw: "raw vmc", SummaryModel: "m"},
		{Source: "git", Collection: "mnemosyne", ExternalID: "abc", ContentHash: "abc",
			Title: "add systemd timer", Summary: "Hourly ingestion with a systemd user timer.",
			Keywords: []string{"systemd", "timer"}, Raw: "raw commit", SummaryModel: "m",
			Metadata: map[string]string{"sha": "abc"}},
	}
	for _, d := range docs {
		if err := s.Upsert(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	// Same key: replaced, not duplicated.
	docs[0].ContentHash = "h2"
	if err := s.Upsert(ctx, docs[0]); err != nil {
		t.Fatal(err)
	}
	hashes, err := s.Hashes(ctx, "obsidian", "thot")
	if err != nil || len(hashes) != 1 || hashes["vmc.md"] != "h2" {
		t.Fatalf("hashes: %v, %v", hashes, err)
	}

	// Stemming ("filtres" matches "filtre"), case folding, and query syntax
	// characters taken as plain text.
	for _, q := range []string{"filtre ventilation", "FILTRES", "vmc: (janvier"} {
		hits, err := s.Search(ctx, q, "", "", 10)
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		if len(hits) != 1 || hits[0].ExternalID != "vmc.md" || hits[0].Score <= 0 {
			t.Fatalf("search %q: unexpected hits %+v", q, hits)
		}
	}
	if hits, err := s.Search(ctx, "timer", "obsidian", "", 10); err != nil || len(hits) != 0 {
		t.Fatalf("source filter: %+v, %v", hits, err)
	}

	hits, err := s.Search(ctx, "systemd", "", "", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("search systemd: %+v, %v", hits, err)
	}
	d, err := s.Get(ctx, hits[0].ID)
	if err != nil || d.Raw != "raw commit" || d.Metadata["sha"] != "abc" {
		t.Fatalf("get: %+v, %v", d, err)
	}
	if _, err := s.Get(ctx, 999999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
