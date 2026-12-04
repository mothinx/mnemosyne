// Package config loads the mnemo configuration file.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/mothinx/mnemosyne/source"
)

// EnvDatabaseURL overrides [database].url when set.
const EnvDatabaseURL = "MNEMO_DATABASE_URL"

type Config struct {
	Database   Database
	Summarizer Summarizer
	// Sources are built by their plugins from the [[sources]] tables.
	Sources []source.Instance
}

// file is the TOML layout of the configuration.
type file struct {
	Database   Database      `toml:"database"`
	Summarizer Summarizer    `toml:"summarizer"`
	Sources    []sourceEntry `toml:"sources"`
}

type Database struct {
	URL string `toml:"url"`
}

type Summarizer struct {
	Command       string          `toml:"command"`
	Model         string          `toml:"model"`
	MaxInputChars int             `toml:"max_input_chars"`
	Timeout       source.Duration `toml:"timeout"`
}

// sourceEntry is one [[sources]] table before its plugin decodes the options.
type sourceEntry struct {
	Type    string         `toml:"type"`
	Name    string         `toml:"name"`
	Options toml.Primitive `toml:"options"`
}

// DefaultPath returns $XDG_CONFIG_HOME/mnemosyne/config.toml.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "mnemosyne", "config.toml")
}

// Load reads the file at path, applies defaults and builds every source
// with the plugin of its type, looked up in reg.
func Load(path string, reg *source.Registry) (*Config, error) {
	var f file
	md, err := toml.DecodeFile(path, &f)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	c := Config{Database: f.Database, Summarizer: f.Summarizer}
	if c.Sources, err = buildSources(md, f.Sources, reg); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	// Checked after the plugins decoded their options, so a misspelt option
	// is reported too.
	if u := md.Undecoded(); len(u) > 0 {
		return nil, fmt.Errorf("config %s: unknown key %q", path, u[0].String())
	}
	if v := os.Getenv(EnvDatabaseURL); v != "" {
		c.Database.URL = v
	}
	if c.Summarizer.Command == "" {
		c.Summarizer.Command = "claude"
	}
	if c.Summarizer.Model == "" {
		c.Summarizer.Model = "haiku"
	}
	if c.Summarizer.MaxInputChars == 0 {
		c.Summarizer.MaxInputChars = 60000
	}
	if c.Summarizer.Timeout.Duration == 0 {
		c.Summarizer.Timeout.Duration = 3 * time.Minute
	}
	return &c, nil
}

func buildSources(md toml.MetaData, entries []sourceEntry, reg *source.Registry) ([]source.Instance, error) {
	var out []source.Instance
	seen := map[string]bool{}
	for i, e := range entries {
		p, ok := reg.Lookup(e.Type)
		if !ok {
			return nil, fmt.Errorf("sources[%d]: unknown type %q (available: %s)", i, e.Type, strings.Join(reg.Types(), ", "))
		}
		if e.Name == "" {
			return nil, fmt.Errorf("sources[%d] (%s): name is required", i, e.Type)
		}
		id := e.Type + "/" + e.Name
		if seen[id] {
			return nil, fmt.Errorf("sources: %s defined twice", id)
		}
		seen[id] = true
		src, err := p.New(func(v any) error { return md.PrimitiveDecode(e.Options, v) })
		if err != nil {
			return nil, fmt.Errorf("sources %s: %w", id, err)
		}
		out = append(out, source.Instance{Type: e.Type, Name: e.Name, Guidance: p.Guidance, Source: src})
	}
	return out, nil
}
