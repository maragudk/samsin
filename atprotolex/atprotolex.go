// Package atprotolex embeds Lexicons of the atproto project, and adds them to a Lexicon catalog without the network.
//
// The Lexicon files are copied unmodified from the atproto project, under its MIT or Apache 2.0 license. The README
// beside them names their source.
package atprotolex

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

	"github.com/bluesky-social/indigo/atproto/lexicon"
)

//go:embed com
var files embed.FS

// AddTo the catalog every Lexicon embedded in this package, apart from those the catalog already has a definition of.
func AddTo(catalog *lexicon.BaseCatalog) error {
	return fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".json" {
			return err
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		var sf lexicon.SchemaFile
		if err := json.Unmarshal(b, &sf); err != nil {
			return fmt.Errorf("error parsing %v: %w", p, err)
		}
		for name := range sf.Defs {
			if _, err := catalog.Resolve(sf.ID + "#" + name); err == nil {
				return nil
			}
		}
		if err := catalog.AddSchemaFile(sf); err != nil {
			return fmt.Errorf("error adding %v: %w", p, err)
		}
		return nil
	})
}
