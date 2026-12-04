// Command mnemo feeds and queries the Mnemosyne knowledge base.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/mothinx/mnemosyne/internal/config"
	"github.com/mothinx/mnemosyne/internal/pipeline"
	"github.com/mothinx/mnemosyne/internal/store"
	"github.com/mothinx/mnemosyne/internal/summarize"
	"github.com/mothinx/mnemosyne/source"
	_ "github.com/mothinx/mnemosyne/source/all"
)

const usage = `mnemo — personal knowledge base

Usage:
  mnemo [--config FILE] <command> [flags]

Commands:
  sources                 list the available source types and their options
  migrate                 create or upgrade the database schema
  ingest                  summarise and store what is new in the sources
      --source TYPE       only the sources of this type
      --limit N           summarise at most N documents
      --dry-run           list what would be ingested
  search QUERY...         BM25 search over titles, summaries and keywords
      --limit N           number of results (default 10)
      --source TYPE       filter by source type
      --collection NAME   filter by source name
      --json              machine-readable output
  get ID                  print the raw text of a document
      --json              full record as JSON
  status                  document counts per source
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mnemo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	global := flag.NewFlagSet("mnemo", flag.ContinueOnError)
	global.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	cfgPath := global.String("config", config.DefaultPath(), "configuration file")
	if err := global.Parse(args); err != nil {
		return err
	}
	if global.NArg() == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("missing command")
	}
	cmd, rest := global.Arg(0), global.Args()[1:]
	switch cmd {
	case "help":
		fmt.Print(usage)
		return nil
	case "sources":
		listPlugins(os.Stdout, source.Default)
		return nil
	}

	cfg, err := config.Load(*cfgPath, source.Default)
	if err != nil {
		return err
	}

	switch cmd {
	case "migrate":
		return withStore(ctx, cfg, func(s *store.Store) error {
			applied, err := s.Migrate(ctx)
			for _, name := range applied {
				fmt.Println("applied", name)
			}
			if err == nil && len(applied) == 0 {
				fmt.Println("schema is up to date")
			}
			return err
		})
	case "ingest":
		return ingest(ctx, cfg, rest)
	case "search":
		return search(ctx, cfg, rest)
	case "get":
		return get(ctx, cfg, rest)
	case "status":
		return withStore(ctx, cfg, func(s *store.Store) error {
			counts, err := s.Counts(ctx)
			if err != nil {
				return err
			}
			for _, c := range counts {
				latest := "-"
				if c.Latest != nil {
					latest = c.Latest.Local().Format("2006-01-02 15:04")
				}
				fmt.Printf("%-12s %-24s %6d  last update %s\n", c.Source, c.Collection, c.Documents, latest)
			}
			return nil
		})
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func withStore(ctx context.Context, cfg *config.Config, fn func(*store.Store) error) error {
	s, err := store.Open(ctx, cfg.Database.URL)
	if err != nil {
		return err
	}
	defer s.Close()
	return fn(s)
}

// listPlugins prints every registered source type with its options.
func listPlugins(w io.Writer, reg *source.Registry) {
	for _, p := range reg.Plugins() {
		fmt.Fprintf(w, "%s\n  %s\n", p.Type, p.Description)
		if p.Example != "" {
			fmt.Fprintf(w, "\n  [[sources]]\n  type = %q\n  name = \"...\"\n  [sources.options]\n", p.Type)
			for line := range strings.SplitSeq(p.Example, "\n") {
				fmt.Fprintf(w, "  %s\n", line)
			}
		}
		fmt.Fprintln(w)
	}
}

// sources returns the configured sources, only those of typ if set.
func sources(cfg *config.Config, typ string) ([]source.Instance, error) {
	if len(cfg.Sources) == 0 {
		return nil, errors.New("no source configured")
	}
	if typ == "" {
		return cfg.Sources, nil
	}
	var out []source.Instance
	types := map[string]bool{}
	for _, s := range cfg.Sources {
		types[s.Type] = true
		if s.Type == typ {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no configured source of type %q (configured: %s)", typ, strings.Join(slices.Sorted(maps.Keys(types)), ", "))
	}
	return out, nil
}

func ingest(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	typ := fs.String("source", "", "only the sources of this type")
	limit := fs.Int("limit", 0, "summarise at most N documents")
	dry := fs.Bool("dry-run", false, "list what would be ingested")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srcs, err := sources(cfg, *typ)
	if err != nil {
		return err
	}
	return withStore(ctx, cfg, func(s *store.Store) error {
		p := &pipeline.Pipeline{
			Store: s,
			Summarizer: &summarize.ClaudeCLI{
				Command:       cfg.Summarizer.Command,
				ModelName:     cfg.Summarizer.Model,
				MaxInputChars: cfg.Summarizer.MaxInputChars,
				Timeout:       cfg.Summarizer.Timeout.Duration,
			},
			Log:    os.Stdout,
			Limit:  *limit,
			DryRun: *dry,
		}
		st, err := p.Run(ctx, srcs)
		fmt.Printf("seen %d, ingested %d, empty %d, failed %d, secrets masked %d, left for next run %d\n",
			st.Seen, st.Ingested, st.Skipped, st.Failed, st.Redactions, st.Remaining)
		return err
	})
}

func search(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	limit := fs.Int("limit", 10, "number of results")
	typ := fs.String("source", "", "filter by source type")
	coll := fs.String("collection", "", "filter by collection")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return errors.New("search: missing query")
	}
	return withStore(ctx, cfg, func(s *store.Store) error {
		hits, err := s.Search(ctx, query, *typ, *coll, *limit)
		if err != nil {
			return err
		}
		if *asJSON {
			if hits == nil {
				hits = []store.Hit{}
			}
			return json.NewEncoder(os.Stdout).Encode(hits)
		}
		if len(hits) == 0 {
			fmt.Println("no match")
			return nil
		}
		for _, h := range hits {
			when := ""
			if h.OccurredAt != nil {
				when = " " + h.OccurredAt.Local().Format("2006-01-02")
			}
			fmt.Printf("#%d  [%s/%s%s]  score %.2f\n%s\n%s\nkeywords: %s\n\n",
				h.ID, h.Source, h.Collection, when, h.Score, h.Title, h.Summary, strings.Join(h.Keywords, ", "))
		}
		return nil
	})
}

func get(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("get", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "full record as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("get: expected one document ID")
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(fs.Arg(0), "#"), 10, 64)
	if err != nil {
		return fmt.Errorf("get: invalid ID %q", fs.Arg(0))
	}
	return withStore(ctx, cfg, func(s *store.Store) error {
		d, err := s.Get(ctx, id)
		if err != nil {
			return err
		}
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(d)
		}
		fmt.Printf("# %s\nsource: %s/%s  id: %s\nuri: %s\n\n%s\n", d.Title, d.Source, d.Collection, d.ExternalID, d.URI, d.Raw)
		return nil
	})
}
