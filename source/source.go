// Package source defines the contract every input of the knowledge base
// implements, and the registry through which source plugins make themselves
// available. Built-in plugins live in the sub-packages.
package source

import (
	"context"
	"errors"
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
	// ExternalID is stable and unique within one configured source.
	ExternalID string
	// Hash changes whenever the content changes.
	Hash string
	Load func() (Document, error)
}

// Source lists everything one configured input currently holds.
type Source interface {
	Items(ctx context.Context) ([]Item, error)
}

// ErrEmpty is returned by Load when a document holds nothing worth keeping.
var ErrEmpty = errors.New("empty document")
