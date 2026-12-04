// Package obsidian is the source plugin for Obsidian vaults.
package obsidian

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mothinx/mnemosyne/source"
)

func init() {
	source.Register(source.Plugin{
		Type:        "obsidian",
		Description: "Markdown notes of an Obsidian vault, one document per note",
		Example: `path = "~/notes"           # vault directory (required)
vault = "notes"            # vault name in obsidian:// links, defaults to the directory name
exclude = ["Templates"]    # vault-relative directories to skip`,
		Guidance: "A personal note: keep the people, places, projects and decisions it names.",
		New:      New,
	})
}

type options struct {
	Path    string   `toml:"path"`
	Vault   string   `toml:"vault"`
	Exclude []string `toml:"exclude"`
}

// New builds a vault source from its configured options.
func New(decode source.Decode) (source.Source, error) {
	var o options
	if err := decode(&o); err != nil {
		return nil, err
	}
	if o.Path = source.ExpandHome(o.Path); o.Path == "" {
		return nil, errors.New("obsidian: path is required")
	}
	if o.Vault == "" {
		o.Vault = filepath.Base(o.Path)
	}
	return &Obsidian{Vault: o.Vault, Path: o.Path, Exclude: o.Exclude}, nil
}

// Obsidian reads the Markdown notes of a vault, one document per note.
type Obsidian struct {
	// Vault is the vault name used in obsidian:// links.
	Vault string
	Path  string
	// Exclude lists vault-relative directories to skip.
	Exclude []string
}

func (o *Obsidian) Items(ctx context.Context) ([]source.Item, error) {
	var items []source.Item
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
		doc := source.Document{
			Raw:        string(b),
			Hint:       strings.TrimSuffix(filepath.Base(rel), ".md"),
			URI:        "obsidian://open?vault=" + url.QueryEscape(o.Vault) + "&file=" + url.QueryEscape(rel),
			OccurredAt: info.ModTime(),
			Metadata:   map[string]string{"path": rel},
		}
		items = append(items, source.Item{
			ExternalID: rel,
			Hash:       hex.EncodeToString(sum[:]),
			Load:       func() (source.Document, error) { return doc, nil },
		})
		return nil
	})
	return items, err
}
