// Package source defines what an input of the knowledge base looks like
// and implements the local ones: Obsidian vaults, git repositories and
// Claude Code sessions.
package source

import (
	"context"
	"time"
)

// Document is one raw unit of knowledge, before redaction and summarising.
type Document struct {
	// Raw is the full text kept in the knowledge base.
	Raw string
	// Hint is an optional human title known from the source itself.
	Hint string
	// URI lets a human open the original.
	URI string
	// OccurredAt is when the content was produced; zero if unknown.
	OccurredAt time.Time
	Metadata   map[string]string
}

// Item is a cheap reference to a document. Load is only called for items
// the knowledge base does not hold yet, or holds with a different Hash.
type Item struct {
	// ExternalID is stable and unique within (Kind, Collection).
	ExternalID string
	// Hash changes whenever the content changes.
	Hash string
	Load func() (Document, error)
}

// Source lists everything an input currently holds.
type Source interface {
	// Kind is the type of input: "obsidian", "git", "claude-code".
	Kind() string
	// Collection is the instance: a vault, a repository, a project.
	Collection() string
	Items(ctx context.Context) ([]Item, error)
}
