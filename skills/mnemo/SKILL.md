---
name: mnemo
description: Search Julien's personal knowledge base (Obsidian notes, git commits, past Claude Code sessions) with the `mnemo` CLI. Use when a question depends on what he wrote, decided or did before — "what did I decide about…", "where did I note…", "how did I fix… last time", "retrouve…" — and the answer is not in the current repository.
---

# Mnemosyne

`mnemo` queries a Postgres knowledge base. Each document has a short summary
(indexed with BM25) and its full raw text.

## Search, then read

1. Search. Flags go before the query.

   ```
   mnemo search --json --limit 8 <terms>
   ```

   Each hit has `id`, `score`, `source` (`obsidian`, `git`, `claude-code`),
   `collection`, `title`, `summary`, `keywords`, `occurred_at`, `uri`.
   Narrow with `--source KIND` or `--collection NAME`.

2. Read the raw text of the hits whose summary looks relevant — the summary
   is an index entry, not evidence.

   ```
   mnemo get <id>
   ```

## Writing queries

- BM25 matches words, not meaning. Use the exact terms the document would
  contain: names, tools, identifiers, error messages. Most content is French;
  query in the language the document was written in.
- Any term may match and rarer terms weigh more, so add synonyms rather than
  filler words.
- No result is not proof of absence: retry with other terms (French and
  English, acronym and expanded form) before concluding.

## Answering

- Cite what you used: title, source and date, plus the `uri`.
- Raw text is stored with secrets masked as `[REDACTED:kind]`; the original
  is at `uri`.
- The base is refreshed hourly and skips Claude Code sessions active in the
  last 30 minutes. `mnemo status` shows the last update per source.
- If `mnemo` fails with "database unreachable", say so: the homelab is only
  reachable from the LAN.
