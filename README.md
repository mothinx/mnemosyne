# Mnemosyne

A shared knowledge base that people and AI assistants can query, for a
project, a team or a whole department. Sources are plugins: each one reads a
system where knowledge is produced and turns it into documents. A pipeline
summarises each new document with a small model and stores the summary and
the raw text in Postgres. `mnemo search` ranks summaries with BM25 and
`mnemo get` returns the raw text.

```
 sources (plugins)          pipeline (scheduled)                     database
 ─────────────────          ────────────────────                     ────────
 plugin A ─┐
 plugin B ─┼─▶ list ▶ skip known ▶ redact ▶ summarise ──────────────▶ Postgres
 plugin C ─┘                        secrets   (Claude Code CLI,        + BM25
                                              headless)               (ParadeDB)
                                                                         ▲
 people / AI assistants ── mnemo search / mnemo get ─────────────────────┘
```

## How it works

- **Sources** (`source/`) are plugins. Each configured source lists its items
  with a content hash, and only items that are new or changed get loaded and
  summarised. A plugin only reads. Redaction, summarising and storage are
  handled by the pipeline.
- **Redaction** (`internal/redact`) masks known token formats, private keys,
  URL passwords and `secret = value` assignments as `[REDACTED:kind]`. It runs
  before the summariser and before storage, so neither sees the secret. It is
  best effort, not a guarantee.
- **Summarising** (`internal/summarize`) runs the Claude Code CLI headless
  (`claude --print`) with a JSON schema, and with no tools, MCP servers,
  settings or session persistence. It returns a title, a summary and keywords
  that keep the exact terms someone would search for. A plugin can add
  instructions about its kind of document.
- **Storage** (`internal/store`) upserts on `(source, collection,
  external_id)`, which is the plugin type, the configured source name and
  the item ID. The BM25 index covers the title, summary and keywords. Raw
  text is stored but not indexed.

## Available plugins

`mnemo sources` lists the compiled-in plugins and their options. Current
examples:

| Type          | Reads                    | One document per |
|---------------|--------------------------|------------------|
| `obsidian`    | an Obsidian vault        | note             |
| `git`         | a git repository         | non-merge commit |
| `claude-code` | Claude Code transcripts  | session          |

To add one, see [Writing a source plugin](#writing-a-source-plugin).

## Setup

### 1. Database

Mnemosyne needs a Postgres database with the ParadeDB `pg_search` extension,
reachable from wherever the pipeline runs and from wherever people search.
The supported hosting is self-hosted on a homelab: `deploy/homelab/` is a
Compose stack running ParadeDB. It stores data in `/srv/data/mnemosyne` and
publishes port 5432. On the server:

```sh
mkdir -p ~/stacks/mnemosyne && cd ~/stacks/mnemosyne
# copy compose.yaml and .env.example from deploy/homelab/ here
cp .env.example .env && chmod 600 .env   # set POSTGRES_PASSWORD
sudo mkdir -p /srv/data/mnemosyne
docker compose config -q && docker compose up -d
```

### 2. Pipeline

The pipeline runs on any machine that can read the configured sources.

```sh
mise install
mise run install                         # builds ~/.local/bin/mnemo
mkdir -p ~/.config/mnemosyne
cp config.example.toml ~/.config/mnemosyne/config.toml
chmod 600 ~/.config/mnemosyne/config.toml   # set the database URL and the sources
mnemo sources                            # available plugins and their options
mnemo migrate
mnemo ingest --dry-run                   # what would be summarised
mnemo ingest --limit 20                  # a first small batch
mise run install-timer                   # hourly systemd user timer
```

The first run makes one model call per document. Use `--limit`, and the
filtering options of the plugins, to keep it bounded.
`MNEMO_DATABASE_URL` overrides the database URL from the file.

### 3. AI assistant (optional)

`skills/mnemo` is a Claude Code skill that teaches the assistant to search
the base and then read the raw text:

```sh
mise run install-skill
```

## Configuring sources

Each input is a `[[sources]]` table. `type` picks the plugin. `name`
identifies the input: it must be unique per type, it is stored as the
collection, and `--collection` filters on it. `[sources.options]` holds the
plugin's own options. Unknown types and misspelt options are rejected when
the file is loaded.

```toml
[[sources]]
type = "git"
name = "backend"
[sources.options]
path = "/srv/repos/backend"
since = "2026-01-01"
```

See `config.example.toml`, and run `mnemo sources` for every option.

## Usage

```sh
mnemo search --limit 5 deployment rollback
mnemo search --json --source git --collection backend timeout
mnemo get 42
mnemo status                             # documents and last update per source
```

Flags go before the query.

## Writing a source plugin

A plugin is a Go package under `source/` that registers itself:

```go
package mysource

import (
	"errors"

	"github.com/mothinx/mnemosyne/source"
)

func init() {
	source.Register(source.Plugin{
		Type:        "my-source",                 // [[sources]] type, stored as `source`
		Description: "What it reads, one document per what",
		Example:     `path = "~/data"           # required`,
		Guidance:    "Optional hint for the summariser about this kind of document.",
		New:         New,
	})
}

type options struct {
	Path string `toml:"path"`
}

// New decodes the [sources.options] table, applies defaults and validates.
func New(decode source.Decode) (source.Source, error) {
	var o options
	if err := decode(&o); err != nil {
		return nil, err
	}
	if o.Path = source.ExpandHome(o.Path); o.Path == "" {
		return nil, errors.New("my-source: path is required")
	}
	return &MySource{path: o.Path}, nil
}
```

The contract (`source/source.go`):

- `Items(ctx)` lists everything the input currently holds, and should be
  cheap. Each `Item` has an `ExternalID` that is stable and unique within the
  source, a `Hash` that changes when the content changes, and a `Load`
  function.
- `Load` is only called for new or changed items. It returns the raw text, an
  optional title hint, a URI to open the original, a date and metadata. When
  there is nothing worth keeping, it returns `source.ErrEmpty`.

Then:

1. Add a blank import of the package to `source/all/all.go`.
2. Test the plugin against a fixture with the conformance kit, and test its
   options with a TOML snippet:

   ```go
   sourcetest.Run(t, &MySource{path: fixtureDir})
   src, err := New(sourcetest.Decoder(t, `path = "/data"`))
   ```

   `source/all` also checks that each plugin's `New` accepts its own
   `Example`.

The built-in plugins under `source/` are complete examples.

## Tests

```sh
mise run test
# Store tests need a throwaway ParadeDB database (its tables are dropped):
MNEMO_TEST_DATABASE_URL=postgres://... go test ./internal/store
```

## Known limits

- The store and its SQL have not been run against a real ParadeDB yet.
- Documents deleted or renamed at the source stay in the base.
- Linux only.
- Plugins are compiled in, so adding one means rebuilding `mnemo`.
