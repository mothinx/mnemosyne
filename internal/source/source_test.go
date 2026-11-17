package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func ids(items []Item) []string {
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

	o := &Obsidian{Name: "thot", Path: dir, Exclude: []string{"Templates"}}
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

func TestGitListsCommits(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "a.txt"), "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "add a")
	write(t, filepath.Join(dir, "a.txt"), "two\n")
	git("commit", "-q", "-am", "change a to two")

	g := &Git{Name: "repo", Path: dir}
	items, err := g.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 commits, got %d", len(items))
	}
	doc, err := items[0].Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Hint != "change a to two" || !strings.Contains(doc.Raw, "+two") || doc.OccurredAt.IsZero() {
		t.Fatalf("unexpected document: %+v", doc)
	}
	if doc.Metadata["author"] != "Ada" || doc.Metadata["sha"] != items[0].ExternalID {
		t.Fatalf("unexpected metadata: %v", doc.Metadata)
	}

	none, err := (&Git{Name: "repo", Path: dir, Author: "nobody"}).Items(context.Background())
	if err != nil || len(none) != 0 {
		t.Fatalf("author filter: got %d items, err %v", len(none), err)
	}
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
	if _, err := items[1].Load(); !errors.Is(err, ErrEmpty) {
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
