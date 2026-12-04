package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mothinx/mnemosyne/source"
)

type fakeSource struct{ path string }

func (fakeSource) Items(context.Context) ([]source.Item, error) { return nil, nil }

func registry() *source.Registry {
	r := source.NewRegistry()
	r.Register(source.Plugin{
		Type:     "fake",
		Guidance: "be brief",
		New: func(decode source.Decode) (source.Source, error) {
			var o struct {
				Path string `toml:"path"`
			}
			if err := decode(&o); err != nil {
				return nil, err
			}
			if o.Path == "" {
				return nil, errors.New("path is required")
			}
			return fakeSource{path: o.Path}, nil
		},
	})
	return r
}

func load(t *testing.T, content string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path, registry())
}

func TestLoadBuildsSourcesWithTheirPlugin(t *testing.T) {
	c, err := load(t, `
[[sources]]
type = "fake"
name = "one"
[sources.options]
path = "/a"

[[sources]]
type = "fake"
name = "two"
[sources.options]
path = "/b"
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Sources) != 2 {
		t.Fatalf("want 2 sources, got %d", len(c.Sources))
	}
	s := c.Sources[1]
	if s.Type != "fake" || s.Name != "two" || s.Guidance != "be brief" || s.Source.(fakeSource).path != "/b" {
		t.Fatalf("unexpected instance: %+v", s)
	}
	if c.Summarizer.Model != "haiku" || c.Summarizer.Timeout.Duration == 0 {
		t.Fatalf("summarizer defaults not applied: %+v", c.Summarizer)
	}
}

func TestLoadRejectsInvalidSources(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"unknown type": {`[[sources]]
type = "nope"
name = "x"`, `unknown type "nope" (available: fake)`},
		"missing name": {`[[sources]]
type = "fake"
[sources.options]
path = "/a"`, "name is required"},
		"duplicate": {`[[sources]]
type = "fake"
name = "x"
[sources.options]
path = "/a"
[[sources]]
type = "fake"
name = "x"
[sources.options]
path = "/b"`, "fake/x defined twice"},
		"plugin validation": {`[[sources]]
type = "fake"
name = "x"`, "fake/x: path is required"},
		"unknown option": {`[[sources]]
type = "fake"
name = "x"
[sources.options]
path = "/a"
pth = "/b"`, `unknown key "sources.options.pth"`},
		"unknown top-level key": {`[sumarizer]
model = "x"`, `unknown key "sumarizer"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.content)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
