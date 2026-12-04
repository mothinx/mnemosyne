// Package claudecode is the source plugin for Claude Code session transcripts.
package claudecode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mothinx/mnemosyne/source"
)

func init() {
	source.Register(source.Plugin{
		Type:        "claude-code",
		Description: "Claude Code session transcripts, one document per session",
		Example: `path = "~/.claude/projects"  # projects directory (required)
min_idle = "30m"             # skip sessions modified more recently (default 30m)`,
		Guidance: "A work session with an AI assistant: say what problem was tackled, what was decided and how it ended.",
		New:      New,
	})
}

type options struct {
	Path    string          `toml:"path"`
	MinIdle source.Duration `toml:"min_idle"`
}

// New builds a sessions source from its configured options.
func New(decode source.Decode) (source.Source, error) {
	var o options
	if err := decode(&o); err != nil {
		return nil, err
	}
	if o.Path = source.ExpandHome(o.Path); o.Path == "" {
		return nil, errors.New("claude-code: path is required")
	}
	if o.MinIdle.Duration == 0 {
		o.MinIdle.Duration = 30 * time.Minute
	}
	return &ClaudeCode{Path: o.Path, MinIdle: o.MinIdle.Duration}, nil
}

// ClaudeCode reads Claude Code session transcripts
// (<Path>/<project>/<session>.jsonl), one document per session.
type ClaudeCode struct {
	// Path is the projects directory, usually ~/.claude/projects.
	Path string
	// MinIdle skips sessions modified more recently, so a session still in
	// progress is not summarised on every run.
	MinIdle time.Duration
	// Now is replaceable in tests.
	Now func() time.Time
}

func (c *ClaudeCode) Items(ctx context.Context) ([]source.Item, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	// Top-level session files only: subagent transcripts live in subdirectories.
	files, err := filepath.Glob(filepath.Join(c.Path, "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var items []source.Item
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := os.Stat(f)
		if err != nil {
			return nil, err
		}
		if now().Sub(info.ModTime()) < c.MinIdle {
			continue
		}
		items = append(items, source.Item{
			ExternalID: strings.TrimSuffix(filepath.Base(f), ".jsonl"),
			Hash:       fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano()),
			Load:       func() (source.Document, error) { return loadSession(f) },
		})
	}
	return items, nil
}

type sessionLine struct {
	Type        string    `json:"type"`
	IsSidechain bool      `json:"isSidechain"`
	IsMeta      bool      `json:"isMeta"`
	Timestamp   time.Time `json:"timestamp"`
	Cwd         string    `json:"cwd"`
	GitBranch   string    `json:"gitBranch"`
	AITitle     string    `json:"aiTitle"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type contentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// loadSession renders a transcript as readable text: what the user asked,
// what the assistant answered and which tools it called. Tool results and
// thinking are dropped: they are bulky and mostly restate the rest.
func loadSession(path string) (source.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return source.Document{}, err
	}
	defer f.Close()

	var (
		b        strings.Builder
		doc      = source.Document{Metadata: map[string]string{}}
		userText bool
	)
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			var l sessionLine
			if json.Unmarshal(line, &l) == nil {
				renderLine(&b, &doc, &userText, l)
			}
		}
		if err != nil {
			break
		}
	}
	if !userText {
		return source.Document{}, source.ErrEmpty
	}
	doc.Raw = b.String()
	doc.URI = "file://" + path
	return doc, nil
}

func renderLine(b *strings.Builder, doc *source.Document, userText *bool, l sessionLine) {
	if l.Type == "ai-title" && l.AITitle != "" {
		doc.Hint = l.AITitle
		return
	}
	if (l.Type != "user" && l.Type != "assistant") || l.IsSidechain || l.IsMeta {
		return
	}
	if doc.OccurredAt.IsZero() && !l.Timestamp.IsZero() {
		doc.OccurredAt = l.Timestamp
	}
	if l.Cwd != "" {
		doc.Metadata["cwd"] = l.Cwd
	}
	if l.GitBranch != "" {
		doc.Metadata["git_branch"] = l.GitBranch
	}

	var text []string
	var s string
	var blocks []contentBlock
	if json.Unmarshal(l.Message.Content, &s) == nil {
		text = append(text, s)
	} else if json.Unmarshal(l.Message.Content, &blocks) == nil {
		for _, blk := range blocks {
			switch blk.Type {
			case "text":
				text = append(text, blk.Text)
			case "tool_use":
				text = append(text, "[tool "+blk.Name+"] "+toolInput(blk.Input))
			}
		}
	}
	body := strings.TrimSpace(strings.Join(text, "\n"))
	if body == "" {
		return
	}
	if l.Type == "user" {
		*userText = true
		b.WriteString("## User\n\n")
	} else {
		b.WriteString("## Assistant\n\n")
	}
	b.WriteString(body)
	b.WriteString("\n\n")
}

// toolInput keeps the one field that tells what a tool call was about.
func toolInput(raw json.RawMessage) string {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	for _, k := range []string{"command", "file_path", "pattern", "query", "url", "description", "skill"} {
		if v, ok := in[k].(string); ok && v != "" {
			if r := []rune(v); len(r) > 300 {
				v = string(r[:300]) + "…"
			}
			return v
		}
	}
	return ""
}
