package summarize

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	s, err := parse([]byte(`{"is_error":false,"result":"ignored","structured_output":{"title":" T ","summary":"S","keywords":["a","b"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "T" || s.Summary != "S" || len(s.Keywords) != 2 {
		t.Fatalf("unexpected summary: %+v", s)
	}

	// Older CLI versions only fill "result".
	s, err = parse([]byte(`{"is_error":false,"result":"{\"title\":\"T\",\"summary\":\"S\",\"keywords\":[]}"}`))
	if err != nil || s.Title != "T" {
		t.Fatalf("fallback to result: %+v, %v", s, err)
	}

	for _, bad := range []string{
		`{"is_error":true,"result":"rate limited"}`,
		`{"is_error":false,"result":"plain text"}`,
		`{"is_error":false,"structured_output":{"title":"","summary":"S","keywords":[]}}`,
		`not json`,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Fatalf("want an error for %s", bad)
		}
	}
}

func TestTruncateKeepsHeadAndTail(t *testing.T) {
	in := strings.Repeat("a", 100) + strings.Repeat("é", 100) + strings.Repeat("z", 100)
	got := truncate(in, 90)
	if !strings.HasPrefix(got, strings.Repeat("a", 60)) || !strings.HasSuffix(got, strings.Repeat("z", 30)) {
		t.Fatalf("unexpected truncation: %q", got)
	}
	if !strings.Contains(got, "omitted") {
		t.Fatal("truncation is not marked")
	}
	if truncate("short", 90) != "short" {
		t.Fatal("short text was altered")
	}
}

func TestPromptWrapsDocument(t *testing.T) {
	got := prompt(Input{Kind: "git", Hint: "fix bug", Text: "body"}, 100)
	want := "Source type: git\nSource title: fix bug\n<document>\nbody\n</document>\n"
	if got != want {
		t.Fatalf("unexpected prompt: %q", got)
	}
}

func TestPromptIncludesGuidance(t *testing.T) {
	got := prompt(Input{Kind: "git", Guidance: "say why", Text: "body"}, 100)
	want := "Source type: git\nInstructions: say why\n<document>\nbody\n</document>\n"
	if got != want {
		t.Fatalf("unexpected prompt: %q", got)
	}
}
