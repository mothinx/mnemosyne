package claudecode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

const session = `{"type":"permission-mode","permissionMode":"default","sessionId":"s1"}
{"type":"user","isSidechain":false,"timestamp":"2026-11-10T09:00:00.000Z","cwd":"/home/u/proj","gitBranch":"main","message":{"role":"user","content":"Pourquoi le build casse ?"}}
{"type":"assistant","isSidechain":false,"timestamp":"2026-11-10T09:00:05.000Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"Je regarde."},{"type":"tool_use","name":"Bash","input":{"command":"go build ./..."}}]}}
{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"huge output"}]}}
{"type":"user","isSidechain":true,"message":{"role":"user","content":"subagent prompt"}}
{"type":"ai-title","aiTitle":"Debug du build Go","sessionId":"s1"}
not json
`

func TestClaudeCodeRendersSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "-home-u-proj", "s1.jsonl")
	write(t, path, session)
	write(t, filepath.Join(dir, "-home-u-proj", "s1", "subagents", "agent.jsonl"), session)
	write(t, filepath.Join(dir, "-home-u-proj", "s2.jsonl"), `{"type":"mode","mode":"x"}`+"\n")

	old := time.Now().Add(-2 * time.Hour)
	for _, f := range []string{path, filepath.Join(dir, "-home-u-proj", "s2.jsonl")} {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}

	c := &ClaudeCode{Path: dir, MinIdle: time.Hour}
	sourcetest.Run(t, c)
	items, err := c.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ids(items), ","); got != "s1,s2" {
		t.Fatalf("unexpected sessions: %s", got)
	}
	doc, err := items[0].Load()
	if err != nil {
		t.Fatal(err)
	}
	want := "## User\n\nPourquoi le build casse ?\n\n## Assistant\n\nJe regarde.\n[tool Bash] go build ./...\n\n"
	if doc.Raw != want {
		t.Fatalf("unexpected transcript:\n%q", doc.Raw)
	}
	if doc.Hint != "Debug du build Go" || doc.Metadata["cwd"] != "/home/u/proj" || doc.Metadata["git_branch"] != "main" {
		t.Fatalf("unexpected document: %+v", doc)
	}
	if doc.OccurredAt.Format(time.RFC3339) != "2026-11-10T09:00:00Z" {
		t.Fatalf("unexpected date: %s", doc.OccurredAt)
	}
	if _, err := items[1].Load(); !errors.Is(err, source.ErrEmpty) {
		t.Fatalf("want ErrEmpty for a session without user text, got %v", err)
	}

	// A session touched a moment ago is still in progress.
	now := time.Now()
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	items, _ = c.Items(context.Background())
	if got := strings.Join(ids(items), ","); got != "s2" {
		t.Fatalf("active session not skipped: %s", got)
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	src, err := New(sourcetest.Decoder(t, `path = "/srv/projects"`))
	if err != nil {
		t.Fatal(err)
	}
	if c := src.(*ClaudeCode); c.Path != "/srv/projects" || c.MinIdle != 30*time.Minute {
		t.Fatalf("unexpected source: %+v", c)
	}
	src, err = New(sourcetest.Decoder(t, `path = "/srv/projects"
min_idle = "5m"`))
	if err != nil || src.(*ClaudeCode).MinIdle != 5*time.Minute {
		t.Fatalf("min_idle not decoded: %+v, %v", src, err)
	}
	if _, err := New(sourcetest.Decoder(t, ``)); err == nil {
		t.Fatal("want an error without path")
	}
}
