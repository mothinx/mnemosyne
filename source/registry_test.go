package source

import (
	"context"
	"slices"
	"testing"
)

type nopSource struct{}

func (nopSource) Items(context.Context) ([]Item, error) { return nil, nil }

func plugin(typ string) Plugin {
	return Plugin{Type: typ, New: func(Decode) (Source, error) { return nopSource{}, nil }}
}

func TestRegistryListsPluginsSorted(t *testing.T) {
	r := NewRegistry()
	r.Register(plugin("b"))
	r.Register(plugin("a"))
	if got := r.Types(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("unexpected types: %v", got)
	}
	if _, ok := r.Lookup("a"); !ok {
		t.Fatal("registered plugin not found")
	}
	if _, ok := r.Lookup("c"); ok {
		t.Fatal("unknown plugin found")
	}
}

func TestRegistryRejectsInvalidPlugins(t *testing.T) {
	for name, p := range map[string]Plugin{
		"no type":        {New: plugin("x").New},
		"no constructor": {Type: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("want a panic")
				}
			}()
			NewRegistry().Register(p)
		})
	}
}

func TestRegistryRejectsDuplicates(t *testing.T) {
	r := NewRegistry()
	r.Register(plugin("a"))
	defer func() {
		if recover() == nil {
			t.Fatal("want a panic on duplicate type")
		}
	}()
	r.Register(plugin("a"))
}
