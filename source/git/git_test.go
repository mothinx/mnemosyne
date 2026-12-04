package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mothinx/mnemosyne/source/sourcetest"
)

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
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("a.txt", "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "add a")
	write("a.txt", "two\n")
	git("commit", "-q", "-am", "change a to two")

	g := &Git{Path: dir}
	sourcetest.Run(t, g)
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

	none, err := (&Git{Path: dir, Author: "nobody"}).Items(context.Background())
	if err != nil || len(none) != 0 {
		t.Fatalf("author filter: got %d items, err %v", len(none), err)
	}
}

func TestNewValidates(t *testing.T) {
	src, err := New(sourcetest.Decoder(t, `path = "/srv/repo"
author = "ada"
since = "2026-01-01"`))
	if err != nil {
		t.Fatal(err)
	}
	if g := src.(*Git); g.Path != "/srv/repo" || g.Author != "ada" || g.Since != "2026-01-01" {
		t.Fatalf("unexpected source: %+v", g)
	}
	if _, err := New(sourcetest.Decoder(t, `author = "ada"`)); err == nil {
		t.Fatal("want an error without path")
	}
}
