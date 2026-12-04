package obsidian

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mothinx/mnemosyne/source"
	"github.com/mothinx/mnemosyne/source/sourcetest"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ids(items []source.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.ExternalID)
	}
	return out
}

func TestObsidianListsNotesOnly(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Projects/Toit/Devis.md"), "# Devis\ncouvreur")
	write(t, filepath.Join(dir, "Journal/2026-11-14.md"), "vécu")
	write(t, filepath.Join(dir, "Templates/Note.md"), "template")
	write(t, filepath.Join(dir, ".obsidian/workspace.md"), "hidden")
	write(t, filepath.Join(dir, "Excalidraw/Plan.excalidraw.md"), "drawing")
	write(t, filepath.Join(dir, "Empty.md"), "  \n")
	write(t, filepath.Join(dir, "image.png"), "png")

	o := &Obsidian{Vault: "thot", Path: dir, Exclude: []string{"Templates"}}
	sourcetest.Run(t, o)
	items, err := o.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(ids(items), ",")
	if got != "Journal/2026-11-14.md,Projects/Toit/Devis.md" {
		t.Fatalf("unexpected notes: %s", got)
	}
	doc, err := items[1].Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Hint != "Devis" || !strings.Contains(doc.Raw, "couvreur") {
		t.Fatalf("unexpected document: %+v", doc)
	}
	if doc.URI != "obsidian://open?vault=thot&file=Projects%2FToit%2FDevis.md" {
		t.Fatalf("unexpected URI: %s", doc.URI)
	}

	before := items[1].Hash
	write(t, filepath.Join(dir, "Projects/Toit/Devis.md"), "# Devis\nsigné")
	items, _ = o.Items(context.Background())
	if items[1].Hash == before {
		t.Fatal("hash did not change with the content")
	}
}

func TestNewAppliesDefaultsAndValidates(t *testing.T) {
	src, err := New(sourcetest.Decoder(t, `path = "/srv/thot"
exclude = ["Templates"]`))
	if err != nil {
		t.Fatal(err)
	}
	if o := src.(*Obsidian); o.Vault != "thot" || o.Path != "/srv/thot" || len(o.Exclude) != 1 {
		t.Fatalf("unexpected source: %+v", o)
	}
	if _, err := New(sourcetest.Decoder(t, ``)); err == nil {
		t.Fatal("want an error without path")
	}
}
