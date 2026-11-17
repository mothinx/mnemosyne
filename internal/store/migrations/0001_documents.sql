CREATE TABLE documents (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source        text        NOT NULL,
    collection    text        NOT NULL,
    external_id   text        NOT NULL,
    content_hash  text        NOT NULL,
    title         text        NOT NULL,
    summary       text        NOT NULL,
    keywords      text[]      NOT NULL DEFAULT '{}',
    -- title + summary + keywords: the only text the BM25 index sees.
    search_text   text        NOT NULL,
    raw           text        NOT NULL,
    uri           text        NOT NULL DEFAULT '',
    metadata      jsonb       NOT NULL DEFAULT '{}',
    occurred_at   timestamptz,
    summary_model text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source, collection, external_id)
);

-- ParadeDB (pg_search >= 0.26) BM25 index. French stemming and accent
-- folding, because most of the content is French.
CREATE EXTENSION IF NOT EXISTS pg_search;

CREATE INDEX documents_search_idx ON documents
USING bm25 (id, (search_text::pdb.simple('stemmer=french', 'ascii_folding=true')), source, collection);
