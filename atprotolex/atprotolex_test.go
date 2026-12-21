package atprotolex_test

import (
	"testing"

	"github.com/bluesky-social/indigo/atproto/lexicon"
	"maragu.dev/is"

	"maragu.dev/samsin/atprotolex"
)

func TestAddTo(t *testing.T) {
	t.Run("adds com.atproto.repo.strongRef to an empty catalog", func(t *testing.T) {
		catalog := lexicon.NewBaseCatalog()
		is.NotError(t, atprotolex.AddTo(catalog))

		schema, err := catalog.Resolve("com.atproto.repo.strongRef")
		is.NotError(t, err)
		object, ok := schema.Def.(lexicon.SchemaObject)
		is.True(t, ok)
		is.EqualSlice(t, []string{"uri", "cid"}, object.Required)
	})

	t.Run("keeps a Lexicon that the catalog already has", func(t *testing.T) {
		catalog := lexicon.NewBaseCatalog()
		is.NotError(t, catalog.AddSchemaFile(lexicon.SchemaFile{
			Lexicon: 1,
			ID:      "com.atproto.repo.strongRef",
			Defs: map[string]lexicon.SchemaDef{
				"main": {Inner: lexicon.SchemaObject{Type: "object", Required: []string{"uri"}, Properties: map[string]lexicon.SchemaDef{
					"uri": {Inner: lexicon.SchemaString{Type: "string"}},
				}}},
			},
		}))

		is.NotError(t, atprotolex.AddTo(catalog))

		schema, err := catalog.Resolve("com.atproto.repo.strongRef")
		is.NotError(t, err)
		is.EqualSlice(t, []string{"uri"}, schema.Def.(lexicon.SchemaObject).Required)
	})
}
