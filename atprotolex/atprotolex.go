// Package atprotolex holds Lexicons of the atproto project that samsin's Lexicons refer to, so that records can be
// validated without the network.
//
// The Lexicon files are copied unmodified from the atproto project, under its MIT or Apache 2.0 license. The README
// beside them names their source.
package atprotolex

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/bluesky-social/indigo/atproto/lexicon"
)

//go:embed com
var files embed.FS

// AddTo the catalog every Lexicon embedded in this package, apart from those the catalog already has a definition of.
func AddTo(catalog *lexicon.BaseCatalog) error {
	return fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		var sf lexicon.SchemaFile
		if err := json.Unmarshal(b, &sf); err != nil {
			return fmt.Errorf("error parsing %v: %w", path, err)
		}
		for name := range sf.Defs {
			if _, err := catalog.Resolve(sf.ID + "#" + name); err == nil {
				return nil
			}
		}
		if err := catalog.AddSchemaFile(sf); err != nil {
			return fmt.Errorf("error adding %v: %w", path, err)
		}
		return nil
	})
}
