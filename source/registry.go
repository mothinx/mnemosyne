package source

import (
	"fmt"
	"slices"
	"strings"
)

// Decode fills v with the plugin-specific options of one configured source.
// It rejects nothing by itself: unknown keys are reported by the caller once
// every source is built.
type Decode func(v any) error

// Plugin is a kind of source, such as "git". A plugin registers itself from
// an init function; each [[sources]] entry of that type becomes one Source.
type Plugin struct {
	// Type identifies the plugin in the configuration and in the store.
	Type string
	// Description is one line shown by `mnemo sources`.
	Description string
	// Example is a TOML snippet of the options, shown by `mnemo sources`.
	Example string
	// Guidance is optional extra instruction for the summariser about this
	// kind of document.
	Guidance string
	// New decodes the options, applies defaults and validates them.
	New func(decode Decode) (Source, error)
}

// Instance is one configured source, ready for the pipeline.
type Instance struct {
	Type     string
	Name     string
	Guidance string
	Source   Source
}

// Registry holds the available plugins by type.
type Registry struct {
	plugins map[string]Plugin
}

func NewRegistry() *Registry {
	return &Registry{plugins: map[string]Plugin{}}
}

// Register adds a plugin. It panics on a programming error: a missing type
// or constructor, or a type registered twice.
func (r *Registry) Register(p Plugin) {
	if p.Type == "" || p.New == nil {
		panic("source: plugin without type or constructor")
	}
	if _, dup := r.plugins[p.Type]; dup {
		panic(fmt.Sprintf("source: plugin %q registered twice", p.Type))
	}
	r.plugins[p.Type] = p
}

func (r *Registry) Lookup(typ string) (Plugin, bool) {
	p, ok := r.plugins[typ]
	return p, ok
}

// Plugins returns every registered plugin, sorted by type.
func (r *Registry) Plugins() []Plugin {
	out := make([]Plugin, 0, len(r.plugins))
	for _, p := range r.plugins {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Plugin) int { return strings.Compare(a.Type, b.Type) })
	return out
}

// Types returns the registered types, sorted.
func (r *Registry) Types() []string {
	var out []string
	for _, p := range r.Plugins() {
		out = append(out, p.Type)
	}
	return out
}

// Default is the registry built-in plugins register into.
var Default = NewRegistry()

// Register adds a plugin to Default.
func Register(p Plugin) { Default.Register(p) }
