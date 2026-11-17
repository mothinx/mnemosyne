// Package config loads the mnemo configuration file.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// EnvDatabaseURL overrides [database].url when set.
const EnvDatabaseURL = "MNEMO_DATABASE_URL"

type Config struct {
	Database   Database   `toml:"database"`
	Summarizer Summarizer `toml:"summarizer"`
	Sources    Sources    `toml:"sources"`
}

type Database struct {
	URL string `toml:"url"`
}

type Summarizer struct {
	Command       string   `toml:"command"`
	Model         string   `toml:"model"`
	MaxInputChars int      `toml:"max_input_chars"`
	Timeout       Duration `toml:"timeout"`
}

type Sources struct {
	Obsidian   []Obsidian   `toml:"obsidian"`
	Git        []Git        `toml:"git"`
	ClaudeCode []ClaudeCode `toml:"claude_code"`
}

type Obsidian struct {
	Name    string   `toml:"name"`
	Path    string   `toml:"path"`
	Exclude []string `toml:"exclude"`
}

type Git struct {
	Name   string `toml:"name"`
	Path   string `toml:"path"`
	Author string `toml:"author"`
	Since  string `toml:"since"`
}

type ClaudeCode struct {
	Path    string   `toml:"path"`
	MinIdle Duration `toml:"min_idle"`
}

// Duration is a time.Duration that decodes from a TOML string such as "30m".
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	d.Duration = v
	return nil
}

// DefaultPath returns $XDG_CONFIG_HOME/mnemosyne/config.toml.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "mnemosyne", "config.toml")
}

// Load reads the file at path, applies defaults and expands "~" in paths.
func Load(path string) (*Config, error) {
	var c Config
	md, err := toml.DecodeFile(path, &c)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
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
	for i := range c.Sources.Obsidian {
		o := &c.Sources.Obsidian[i]
		if o.Path = expand(o.Path); o.Path == "" {
			return nil, errors.New("config: sources.obsidian entry without path")
		}
		if o.Name == "" {
			o.Name = filepath.Base(o.Path)
		}
	}
	for i := range c.Sources.Git {
		g := &c.Sources.Git[i]
		if g.Path = expand(g.Path); g.Path == "" {
			return nil, errors.New("config: sources.git entry without path")
		}
		if g.Name == "" {
			g.Name = filepath.Base(g.Path)
		}
	}
	for i := range c.Sources.ClaudeCode {
		cc := &c.Sources.ClaudeCode[i]
		if cc.Path = expand(cc.Path); cc.Path == "" {
			return nil, errors.New("config: sources.claude_code entry without path")
		}
		if cc.MinIdle.Duration == 0 {
			cc.MinIdle.Duration = 30 * time.Minute
		}
	}
	return &c, nil
}

func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}
