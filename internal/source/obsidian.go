package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Obsidian reads the Markdown notes of a vault, one document per note.
type Obsidian struct {
	Name string
	Path string
	// Exclude lists vault-relative directories to skip.
	Exclude []string
}

func (o *Obsidian) Kind() string       { return "obsidian" }
func (o *Obsidian) Collection() string { return o.Name }

func (o *Obsidian) Items(ctx context.Context) ([]Item, error) {
	var items []Item
	err := filepath.WalkDir(o.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(o.Path, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || slices.Contains(o.Exclude, rel)) {
				return filepath.SkipDir
			}
			return nil
		}
		// Excalidraw drawings are Markdown files holding compressed JSON.
		if !strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, ".excalidraw.md") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(b)) == "" {
			return nil
		}
		sum := sha256.Sum256(b)
		info, err := d.Info()
		if err != nil {
			return err
		}
		doc := Document{
			Raw:        string(b),
			Hint:       strings.TrimSuffix(filepath.Base(rel), ".md"),
			URI:        "obsidian://open?vault=" + url.QueryEscape(o.Name) + "&file=" + url.QueryEscape(rel),
			OccurredAt: info.ModTime(),
			Metadata:   map[string]string{"path": rel},
		}
		items = append(items, Item{
			ExternalID: rel,
			Hash:       hex.EncodeToString(sum[:]),
			Load:       func() (Document, error) { return doc, nil },
		})
		return nil
	})
	return items, err
}
