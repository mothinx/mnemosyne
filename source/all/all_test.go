package all

import (
	"testing"

	"github.com/mothinx/mnemosyne/source"
	"github.com/mothinx/mnemosyne/source/sourcetest"
)

// The example shown by `mnemo sources` must be a valid configuration.
func TestExamplesAreValidOptions(t *testing.T) {
	for _, p := range source.Default.Plugins() {
		t.Run(p.Type, func(t *testing.T) {
			if p.Description == "" || p.Example == "" {
				t.Fatal("plugin without description or example")
			}
			if _, err := p.New(sourcetest.Decoder(t, p.Example)); err != nil {
				t.Fatalf("example rejected: %v", err)
			}
		})
	}
}
