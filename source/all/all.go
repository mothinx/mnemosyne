// Package all registers every built-in source plugin. Import it for its
// side effects; add a line here when adding a plugin.
package all

import (
	_ "github.com/mothinx/mnemosyne/source/claudecode"
	_ "github.com/mothinx/mnemosyne/source/git"
	_ "github.com/mothinx/mnemosyne/source/obsidian"
)
