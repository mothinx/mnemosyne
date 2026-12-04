---
name: mnemo
description: Search the shared Mnemosyne knowledge base with the `mnemo` CLI. Use when a question depends on what was written, decided or done before in the project, team or department — "what did we decide about…", "where is it documented…", "how was… fixed last time", "retrouve…" — and the answer is not in the current repository.
---

# Mnemosyne

`mnemo` queries a Postgres knowledge base. Each document has a short summary
(indexed with BM25) and its full raw text.

## Search, then read

1. Search. Flags go before the query.

   ```
   mnemo search --json --limit 8 <terms>
   ```

   Each hit has `id`, `score`, `source` (the source type, such as
   `obsidian`, `git`, `claude-code`), `collection` (the configured source
   name), `title`, `summary`, `keywords`, `occurred_at`, `uri`.
   Narrow with `--source TYPE` or `--collection NAME`; `mnemo status` lists
   the types and collections present.

2. Read the raw text of the hits whose summary looks relevant — the summary
   is an index entry, not evidence.

   ```
   mnemo get <id>
   ```

## Writing queries

- BM25 matches words, not meaning. Use the exact terms the document would
  contain: names, tools, identifiers, error messages. Query in the language
  the documents are written in.
- Any term may match and rarer terms weigh more, so add synonyms rather than
  filler words.
- No result is not proof of absence: retry with other terms (French and
  English, acronym and expanded form) before concluding.

## Answering

- Cite what you used: title, source and date, plus the `uri`.
- Raw text is stored with secrets masked as `[REDACTED:kind]`; the original
  is at `uri`.
- The base is refreshed periodically, so the latest changes may be missing.
  `mnemo status` shows the last update per source.
- If `mnemo` fails with "database unreachable", say so rather than answering
  from memory.
