// Package pipeline moves new documents from the sources to the store:
// list, skip what is known, redact, summarise, upsert.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/mothinx/mnemosyne/internal/redact"
	"github.com/mothinx/mnemosyne/internal/source"
	"github.com/mothinx/mnemosyne/internal/store"
	"github.com/mothinx/mnemosyne/internal/summarize"
)

// Store is the part of the knowledge base the pipeline writes to.
type Store interface {
	Hashes(ctx context.Context, source, collection string) (map[string]string, error)
	Upsert(ctx context.Context, d store.Document) error
}

type Pipeline struct {
	Store      Store
	Summarizer summarize.Summarizer
	Log        io.Writer
	// Limit caps the documents summarised in one run; 0 means no cap.
	Limit int
	// DryRun lists what would be ingested without summarising or writing.
	DryRun bool
}

// Stats counts what one run did.
type Stats struct {
	Seen, Ingested, Skipped, Failed, Redactions int
	// Remaining counts new documents left for the next run by Limit.
	Remaining int
}

// Run ingests every source. A failing document or source does not stop the
// others; the returned error reports that something failed.
func (p *Pipeline) Run(ctx context.Context, sources []source.Source) (Stats, error) {
	var st Stats
	for _, src := range sources {
		if err := p.runSource(ctx, src, &st); err != nil {
			if ctx.Err() != nil {
				return st, ctx.Err()
			}
			st.Failed++
			fmt.Fprintf(p.Log, "FAIL %s/%s: %v\n", src.Kind(), src.Collection(), err)
		}
	}
	if st.Failed > 0 {
		return st, fmt.Errorf("%d failure(s)", st.Failed)
	}
	return st, nil
}

func (p *Pipeline) runSource(ctx context.Context, src source.Source, st *Stats) error {
	items, err := src.Items(ctx)
	if err != nil {
		return err
	}
	known, err := p.Store.Hashes(ctx, src.Kind(), src.Collection())
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		st.Seen++
		if known[it.ExternalID] == it.Hash {
			continue
		}
		label := fmt.Sprintf("%s/%s %s", src.Kind(), src.Collection(), it.ExternalID)
		if p.Limit > 0 && st.Ingested >= p.Limit {
			st.Remaining++
			continue
		}
		if p.DryRun {
			st.Ingested++
			fmt.Fprintf(p.Log, "NEW  %s\n", label)
			continue
		}
		switch n, err := p.ingest(ctx, src, it); {
		case errors.Is(err, source.ErrEmpty):
			st.Skipped++
		case err != nil:
			st.Failed++
			fmt.Fprintf(p.Log, "FAIL %s: %v\n", label, err)
		default:
			st.Ingested++
			st.Redactions += n
			fmt.Fprintf(p.Log, "OK   %s\n", label)
		}
	}
	return nil
}

func (p *Pipeline) ingest(ctx context.Context, src source.Source, it source.Item) (int, error) {
	doc, err := it.Load()
	if err != nil {
		return 0, err
	}
	// Redact before anything leaves the machine: the summariser and the
	// database both only ever see the masked text.
	raw, n := redact.Text(doc.Raw)
	hint, _ := redact.Text(doc.Hint)
	sum, err := p.Summarizer.Summarize(ctx, summarize.Input{Kind: src.Kind(), Hint: hint, Text: raw})
	if err != nil {
		return 0, err
	}
	d := store.Document{
		Source:       src.Kind(),
		Collection:   src.Collection(),
		ExternalID:   it.ExternalID,
		ContentHash:  it.Hash,
		Title:        sum.Title,
		Summary:      sum.Summary,
		Keywords:     sum.Keywords,
		Raw:          raw,
		URI:          doc.URI,
		Metadata:     doc.Metadata,
		SummaryModel: p.Summarizer.Model(),
	}
	if !doc.OccurredAt.IsZero() {
		d.OccurredAt = &doc.OccurredAt
	}
	return n, p.Store.Upsert(ctx, d)
}
