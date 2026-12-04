package pipeline

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mothinx/mnemosyne/internal/store"
	"github.com/mothinx/mnemosyne/internal/summarize"
	"github.com/mothinx/mnemosyne/source"
)

type fakeSource struct{ items []source.Item }

func (f *fakeSource) Items(context.Context) ([]source.Item, error) {
	return f.items, nil
}

func instances(items ...source.Item) []source.Instance {
	return []source.Instance{{Type: "fake", Name: "c", Guidance: "be brief", Source: &fakeSource{items: items}}}
}

func item(id, hash, raw string) source.Item {
	return source.Item{ExternalID: id, Hash: hash, Load: func() (source.Document, error) {
		if raw == "" {
			return source.Document{}, source.ErrEmpty
		}
		return source.Document{Raw: raw, Hint: id}, nil
	}}
}

type fakeStore struct {
	docs map[string]store.Document
}

func (f *fakeStore) Hashes(context.Context, string, string) (map[string]string, error) {
	out := map[string]string{}
	for id, d := range f.docs {
		out[id] = d.ContentHash
	}
	return out, nil
}

func (f *fakeStore) Upsert(_ context.Context, d store.Document) error {
	f.docs[d.ExternalID] = d
	return nil
}

type fakeSummarizer struct {
	seen     []string
	guidance []string
	fail     string
}

func (f *fakeSummarizer) Model() string { return "fake-model" }
func (f *fakeSummarizer) Summarize(_ context.Context, in summarize.Input) (summarize.Summary, error) {
	f.seen = append(f.seen, in.Text)
	f.guidance = append(f.guidance, in.Guidance)
	if f.fail != "" && strings.Contains(in.Text, f.fail) {
		return summarize.Summary{}, errors.New("boom")
	}
	return summarize.Summary{Title: "t", Summary: "s", Keywords: []string{"k"}}, nil
}

func TestRunIngestsOnlyNewOrChanged(t *testing.T) {
	st := &fakeStore{docs: map[string]store.Document{
		"same":    {ExternalID: "same", ContentHash: "h1"},
		"changed": {ExternalID: "changed", ContentHash: "old"},
	}}
	sum := &fakeSummarizer{}
	p := &Pipeline{Store: st, Summarizer: sum, Log: io.Discard}
	stats, err := p.Run(context.Background(), instances(
		item("same", "h1", "unchanged"),
		item("changed", "new", "changed body"),
		item("fresh", "h3", "fresh body"),
		item("empty", "h4", ""),
	))
	if err != nil {
		t.Fatal(err)
	}
	if stats.Seen != 4 || stats.Ingested != 2 || stats.Skipped != 1 || stats.Failed != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(sum.seen) != 2 {
		t.Fatalf("summarizer called %d times, want 2", len(sum.seen))
	}
	if sum.guidance[0] != "be brief" {
		t.Fatalf("plugin guidance not passed to the summarizer: %q", sum.guidance[0])
	}
	got := st.docs["fresh"]
	if got.Source != "fake" || got.Collection != "c" || got.ContentHash != "h3" ||
		got.Title != "t" || got.Raw != "fresh body" || got.SummaryModel != "fake-model" {
		t.Fatalf("unexpected stored document: %+v", got)
	}
	if st.docs["changed"].ContentHash != "new" {
		t.Fatal("changed document was not replaced")
	}
}

func TestRunRedactsBeforeSummarisingAndStoring(t *testing.T) {
	const secret = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	st := &fakeStore{docs: map[string]store.Document{}}
	sum := &fakeSummarizer{}
	p := &Pipeline{Store: st, Summarizer: sum, Log: io.Discard}
	stats, err := p.Run(context.Background(), instances(item("a", "h", "token "+secret)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sum.seen[0], secret) || strings.Contains(st.docs["a"].Raw, secret) {
		t.Fatal("secret reached the summarizer or the store")
	}
	if stats.Redactions != 1 {
		t.Fatalf("want 1 redaction, got %d", stats.Redactions)
	}
}

func TestRunKeepsGoingAfterAFailure(t *testing.T) {
	st := &fakeStore{docs: map[string]store.Document{}}
	p := &Pipeline{Store: st, Summarizer: &fakeSummarizer{fail: "bad"}, Log: io.Discard}
	stats, err := p.Run(context.Background(), instances(item("a", "h", "bad"), item("b", "h", "good")))
	if err == nil {
		t.Fatal("want an error when a document fails")
	}
	if stats.Failed != 1 || stats.Ingested != 1 || len(st.docs) != 1 {
		t.Fatalf("unexpected stats: %+v, stored %d", stats, len(st.docs))
	}
}

func TestRunHonoursLimitAndDryRun(t *testing.T) {
	items := []source.Item{item("a", "h", "x"), item("b", "h", "y"), item("c", "h", "z")}

	st := &fakeStore{docs: map[string]store.Document{}}
	p := &Pipeline{Store: st, Summarizer: &fakeSummarizer{}, Log: io.Discard, Limit: 2}
	stats, err := p.Run(context.Background(), instances(items...))
	if err != nil || stats.Ingested != 2 || stats.Remaining != 1 || len(st.docs) != 2 {
		t.Fatalf("limit: stats %+v, stored %d, err %v", stats, len(st.docs), err)
	}

	st = &fakeStore{docs: map[string]store.Document{}}
	sum := &fakeSummarizer{}
	p = &Pipeline{Store: st, Summarizer: sum, Log: io.Discard, DryRun: true}
	stats, err = p.Run(context.Background(), instances(items...))
	if err != nil || stats.Ingested != 3 || len(st.docs) != 0 || len(sum.seen) != 0 {
		t.Fatalf("dry run: stats %+v, stored %d, summarised %d, err %v", stats, len(st.docs), len(sum.seen), err)
	}
}
