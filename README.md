# Mnemosyne

A personal knowledge base an AI can query. A local pipeline reads what a
machine produces (notes, commits, Claude Code sessions), has a small model
summarise each document, and stores summary and raw text in Postgres on the
homelab. `mnemo search` ranks summaries with BM25; `mnemo get` returns the raw
text.

```
 sources (local)            pipeline (local, systemd timer)          homelab
 ───────────────            ───────────────────────────────          ───────
 Obsidian vault  ─┐
 git repositories ─┼─▶ list ▶ skip known ▶ redact ▶ summarise ─────▶ Postgres
 Claude sessions ─┘                         secrets   (Haiku via      + BM25
                                                      claude -p)     (ParadeDB)
                                                                        ▲
 Claude Code ── skill ── mnemo search / mnemo get ──────────────────────┘
```

## How it works

- **Sources** (`internal/source`) list their items with a content hash. Only
  items that are new, or whose hash changed, are loaded.
  - `obsidian`: one document per note. Hidden directories, `*.excalidraw.md`
    and the configured `exclude` directories are skipped.
  - `git`: one document per non-merge commit (message, stat, patch capped at
    200 kB).
  - `claude-code`: one document per session, rendered as user prompts,
    assistant text and tool calls. Tool results, thinking and subagent
    transcripts are dropped. Sessions modified within `min_idle` are skipped.
- **Redaction** (`internal/redact`) masks known token formats, private keys,
  URL passwords and `secret = value` assignments as `[REDACTED:kind]`. It runs
  before the summariser and before storage, so neither sees the secret. It is
  best effort, not a guarantee.
- **Summarising** (`internal/summarize`) runs `claude --print --model haiku`
  with a JSON schema, no tools, no MCP servers, no settings and no session
  persistence. It returns a title, a summary and keywords written to carry the
  exact terms someone would search for.
- **Storage** (`internal/store`) upserts on `(source, collection,
  external_id)`. The BM25 index covers `search_text` only: title, summary and
  keywords. Raw text is stored but not indexed.

## Setup

### 1. Database (homelab)

`deploy/homelab/` is a Compose stack following the homelab conventions. On
the server:

```sh
mkdir -p ~/stacks/mnemosyne && cd ~/stacks/mnemosyne
# copy compose.yaml and .env.example here
cp .env.example .env && chmod 600 .env   # set POSTGRES_PASSWORD
sudo mkdir -p /srv/data/mnemosyne
docker compose config -q && docker compose up -d
```

Port 5432 is published on the LAN.

### 2. Pipeline (local machine)

```sh
mise install
mise run install                         # builds ~/.local/bin/mnemo
mkdir -p ~/.config/mnemosyne
cp config.example.toml ~/.config/mnemosyne/config.toml
chmod 600 ~/.config/mnemosyne/config.toml   # edit the URL and the sources
mnemo migrate
mnemo ingest --dry-run                   # what would be summarised
mnemo ingest --limit 20                  # a first small batch
mise run install-timer                   # hourly from then on
```

The first full run summarises every note, commit and session: one Haiku call
each. Use `--limit` and `since` (git) to keep it bounded.

### 3. Skill (Claude Code)

```sh
mise run install-skill
```

## Usage

```sh
mnemo search --limit 5 filtre vmc
mnemo search --json --source git systemd timer
mnemo get 42
mnemo status
journalctl --user -u mnemo-ingest -n 50
```

Flags go before the query.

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
- Mail and Slack sources are not implemented.
