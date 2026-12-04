// Package git is the source plugin for git repositories.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/mothinx/mnemosyne/source"
)

func init() {
	source.Register(source.Plugin{
		Type:        "git",
		Description: "History of a git repository, one document per non-merge commit",
		Example: `path = "~/code/project"    # repository (required)
author = "me"              # only commits whose author matches (git --author)
since = "2026-01-01"       # only commits after this date (git --since)`,
		Guidance: "A commit: say what changed and why, and name the files, functions and errors involved.",
		New:      New,
	})
}

type options struct {
	Path   string `toml:"path"`
	Author string `toml:"author"`
	Since  string `toml:"since"`
}

// New builds a repository source from its configured options.
func New(decode source.Decode) (source.Source, error) {
	var o options
	if err := decode(&o); err != nil {
		return nil, err
	}
	if o.Path = source.ExpandHome(o.Path); o.Path == "" {
		return nil, errors.New("git: path is required")
	}
	return &Git{Path: o.Path, Author: o.Author, Since: o.Since}, nil
}

// maxCommitBytes caps the stored patch of a single commit.
const maxCommitBytes = 200_000

// Git reads the history of a repository, one document per non-merge commit.
type Git struct {
	Path string
	// Author optionally restricts to commits whose author matches (git --author).
	Author string
	// Since optionally restricts to commits after a date (git --since).
	Since string
}

func (g *Git) Items(ctx context.Context) ([]source.Item, error) {
	args := []string{"log", "--no-merges", "--format=%H%x1f%aI%x1f%an%x1f%s"}
	if g.Author != "" {
		args = append(args, "--author="+g.Author)
	}
	if g.Since != "" {
		args = append(args, "--since="+g.Since)
	}
	out, err := g.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var items []source.Item
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(line, "\x1f", 4)
		if len(f) != 4 {
			continue
		}
		sha, date, author, subject := f[0], f[1], f[2], f[3]
		items = append(items, source.Item{
			ExternalID: sha,
			Hash:       sha,
			Load: func() (source.Document, error) {
				raw, err := g.run(ctx, "show", "--stat", "--patch", "--format=fuller", sha)
				if err != nil {
					return source.Document{}, err
				}
				if len(raw) > maxCommitBytes {
					raw = strings.ToValidUTF8(raw[:maxCommitBytes], "") + "\n[... patch truncated ...]\n"
				}
				when, _ := time.Parse(time.RFC3339, date)
				return source.Document{
					Raw:        raw,
					Hint:       subject,
					URI:        "git:" + g.Path + "@" + sha,
					OccurredAt: when,
					Metadata:   map[string]string{"sha": sha, "author": author},
				}, nil
			},
		})
	}
	return items, nil
}

func (g *Git) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.Path}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s in %s: %w: %s", args[0], g.Path, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
