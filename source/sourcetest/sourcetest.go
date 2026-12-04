// Package sourcetest checks that a source plugin honours the contract the
// pipeline relies on. Every plugin should run it against a fixture.
package sourcetest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/mothinx/mnemosyne/source"
)

// Run asserts that src lists at least one item, that IDs and hashes are set,
// unique and stable across two listings, and that every item loads to a
// non-empty document or to source.ErrEmpty.
func Run(t *testing.T, src source.Source) {
	t.Helper()
	ctx := context.Background()
	first, err := src.Items(ctx)
	if err != nil {
		t.Fatalf("Items: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("Items returned nothing: the fixture should hold at least one item")
	}
	hashes := map[string]string{}
	for _, it := range first {
		if it.ExternalID == "" || it.Hash == "" {
			t.Fatalf("item without ExternalID or Hash: %+v", it)
		}
		if _, dup := hashes[it.ExternalID]; dup {
			t.Fatalf("ExternalID %q listed twice", it.ExternalID)
		}
		hashes[it.ExternalID] = it.Hash
		if it.Load == nil {
			t.Fatalf("item %q has no Load", it.ExternalID)
		}
		doc, err := it.Load()
		switch {
		case errors.Is(err, source.ErrEmpty):
		case err != nil:
			t.Fatalf("Load %q: %v", it.ExternalID, err)
		case strings.TrimSpace(doc.Raw) == "":
			t.Fatalf("Load %q returned an empty document instead of source.ErrEmpty", it.ExternalID)
		}
	}

	second, err := src.Items(ctx)
	if err != nil {
		t.Fatalf("second Items: %v", err)
	}
	if len(second) != len(first) {
		t.Fatalf("unstable listing: %d items, then %d", len(first), len(second))
	}
	for _, it := range second {
		if h, ok := hashes[it.ExternalID]; !ok || h != it.Hash {
			t.Fatalf("unstable item %q: hash %q, then %q", it.ExternalID, h, it.Hash)
		}
	}
}

// Decoder returns a source.Decode reading the options from a TOML snippet,
// as the configuration would. It fails the test on keys the plugin ignores.
func Decoder(t *testing.T, options string) source.Decode {
	t.Helper()
	return func(v any) error {
		md, err := toml.Decode(options, v)
		if err != nil {
			return err
		}
		if u := md.Undecoded(); len(u) > 0 {
			t.Fatalf("option %q not decoded by the plugin", u[0].String())
		}
		return nil
	}
}
