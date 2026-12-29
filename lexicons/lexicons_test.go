package lexicons_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
	"github.com/rivo/uniseg"
	"hegel.dev/go/hegel"
	"maragu.dev/is"

	"maragu.dev/samsin/atprotolex"
	"maragu.dev/samsin/lexicons"
)

const (
	assistantNSID        = "org.samsin.alpha.assistant"
	personaNSID          = "org.samsin.alpha.persona"
	modelNSID            = "org.samsin.alpha.model"
	conversationMetaNSID = "org.samsin.alpha.conversation.meta"
	partNSID             = "org.samsin.alpha.conversation.part"
	toolsNSID            = "org.samsin.alpha.tools"

	// defsNSID is the Lexicon of the two forms of content, which other Lexicons share. It has no record type.
	defsNSID = "org.samsin.alpha.defs"
)

// examplesDir holds the example records, one directory per record Lexicon, named by its NSID.
var examplesDir = filepath.Join("..", "examples")

func TestValidator_Validate(t *testing.T) {
	v := newValidator(t)

	t.Run("accepts every example record", func(t *testing.T) {
		paths, err := filepath.Glob(filepath.Join(examplesDir, "*", "*.json"))
		is.NotError(t, err)
		is.True(t, len(paths) > 0, "no example records found")

		for _, path := range paths {
			t.Run(path, func(t *testing.T) {
				b, err := os.ReadFile(path)
				is.NotError(t, err)
				nsid := filepath.Base(filepath.Dir(path))
				is.NotError(t, v.Validate(nsid, b))
			})
		}
	})

	for _, c := range recordCases(t) {
		t.Run(c.name, func(t *testing.T) {
			err := validate(t, v, c.nsid, c.record)
			if c.valid {
				is.NotError(t, err)
			} else {
				is.True(t, err != nil, "record was accepted")
			}
		})
	}

	t.Run("rejects a record without $type", func(t *testing.T) {
		record := without(readExample(t, assistantNSID, "assistant.json"), "$type")
		is.True(t, validate(t, v, assistantNSID, record) != nil)
	})

	t.Run("rejects a record whose $type is another Lexicon", func(t *testing.T) {
		record := readExample(t, modelNSID, "brain.json")
		is.True(t, validate(t, v, assistantNSID, record) != nil)
	})

	t.Run("rejects a record type that is not in the Lexicons", func(t *testing.T) {
		record := with(readExample(t, assistantNSID, "assistant.json"), "$type", "org.samsin.alpha.nonexistent")
		is.True(t, validate(t, v, "org.samsin.alpha.nonexistent", record) != nil)
	})

	t.Run("rejects JSON that breaks the atproto data model", func(t *testing.T) {
		err := v.Validate(conversationMetaNSID, []byte(`{"$type": "org.samsin.alpha.conversation.meta", "createdAt": "2026-12-21T09:32:00.000Z", "rating": 4.5}`))
		is.True(t, err != nil, "a float was accepted")
	})

	for _, c := range []struct {
		name, record string
	}{
		{"not valid UTF-8", "{\"$type\": \"org.samsin.alpha.assistant\", \"name\": \"P\xffp\", \"createdAt\": \"2026-12-21T09:30:00.000Z\"}"},
		{"with a lone surrogate escape", `{"$type": "org.samsin.alpha.assistant", "name": "P\ud800p", "createdAt": "2026-12-21T09:30:00.000Z"}`},
		{"with a field given twice", `{"$type": "org.samsin.alpha.assistant", "name": 42, "name": "Pip", "createdAt": "2026-12-21T09:30:00.000Z"}`},
		{"that is not JSON", `not json`},
		{"that is not a JSON object", `["Pip"]`},
	} {
		t.Run("rejects a record "+c.name, func(t *testing.T) {
			is.True(t, v.Validate(assistantNSID, []byte(c.record)) != nil, "record was accepted")
		})
	}

	t.Run("rejects an NSID with a fragment", func(t *testing.T) {
		record := with(readExample(t, assistantNSID, "assistant.json"), "$type", assistantNSID+"#main")
		is.True(t, validate(t, v, assistantNSID+"#main", record) != nil)
	})

	t.Run("rejects a record as a Lexicon that is not a record type", func(t *testing.T) {
		record := with(readExample(t, assistantNSID, "assistant.json"), "$type", "org.samsin.alpha.space.assistant")
		is.True(t, validate(t, v, "org.samsin.alpha.space.assistant", record) != nil)
	})

	// Validate counts graphemes by the rules of Unicode 15.0. Unicode 15.1 added rule GB9c, which keeps an Indic
	// conjunct such as "क्ष" in one grapheme, so Validate counts it as two where current Unicode counts one. The
	// property tests skip the cases where the two versions disagree about a limit, and this test records the
	// disagreement. When it fails, Validate counts by a later Unicode, and the skip in [checkNameLimits] can go.
	for _, f := range []struct {
		nsid, example, field string
		maxGraphemes         int
	}{
		{assistantNSID, "assistant.json", "name", 64},
		{personaNSID, "persona.json", "name", 64},
		{modelNSID, "local-model.json", "displayName", 64},
		{conversationMetaNSID, "titled.json", "title", 128},
	} {
		t.Run(fmt.Sprintf("rejects %v %v of %v Devanagari conjuncts, counting each as two graphemes", f.nsid, f.field, f.maxGraphemes), func(t *testing.T) {
			s := strings.Repeat("क्ष", f.maxGraphemes)
			is.Equal(t, f.maxGraphemes, countGraphemes(s))
			is.Equal(t, 9*f.maxGraphemes, len(s))

			record := with(readExample(t, f.nsid, f.example), f.field, s)
			is.True(t, validate(t, v, f.nsid, record) != nil, "conjuncts are now counted by Unicode 15.1 or later")
		})
	}

	// The fields that are text for people carry two limits, and a value is accepted exactly when it is within both.
	// The generated text mixes scripts, combining marks, and emoji, alone and joined into one grapheme, to pull the
	// two counts apart.
	for _, f := range []struct {
		nsid, example, field   string
		maxGraphemes, maxBytes int
	}{
		{assistantNSID, "assistant.json", "name", 64, 640},
		{personaNSID, "persona.json", "name", 64, 640},
		{modelNSID, "local-model.json", "displayName", 64, 640},
		{conversationMetaNSID, "titled.json", "title", 128, 1280},
	} {
		t.Run(fmt.Sprintf("accepts %v %v exactly when within %v graphemes and %v bytes", f.nsid, f.field, f.maxGraphemes, f.maxBytes), func(t *testing.T) {
			base := readExample(t, f.nsid, f.example)
			hegel.Test(t, func(ht *hegel.T) {
				s := hegel.Draw(ht, personText(f.maxGraphemes, f.maxBytes))
				checkNameLimits(ht, v, f.nsid, base, f.field, s, f.maxGraphemes, f.maxBytes)
			}, hegel.WithTestCases(2000))
		})
	}

	// The identifier fields on the model, a tool's name and description, text held in a record, and the MIME type and
	// the name beside a blob have limits in bytes only, and a value is accepted exactly when it is within them, whatever the characters.
	model := readExample(t, modelNSID, "local-model.json")
	call := readExample(t, partNSID, "04-tool-call.json")
	answer := readExample(t, partNSID, "08-message.json")
	toolSet := readExample(t, toolsNSID, "allotment.json")
	withTool := func(field string, value any) map[string]any {
		tools := slices.Clone(toolSet["tools"].([]any))
		tools[1] = with(tools[1].(map[string]any), field, value)
		return with(toolSet, "tools", tools)
	}
	for _, f := range []struct {
		nsid, field        string
		minBytes, maxBytes int
		set                func(s string) map[string]any
		cases              int
	}{
		{modelNSID, "name", 0, 256, func(s string) map[string]any { return with(model, "name", s) }, 2000},
		{modelNSID, "provider", 0, 128, func(s string) map[string]any { return with(model, "provider", s) }, 2000},
		{partNSID, "name of a tool call", 0, 256, func(s string) map[string]any {
			return with(call, "kind", with(call["kind"].(map[string]any), "name", s))
		}, 2000},
		{partNSID, "text of the clear content", 0, 20480, func(s string) map[string]any {
			return with(answer, "clearContent", textForm(s))
		}, 500},
		{partNSID, "text of the opaque content", 0, 20480, func(s string) map[string]any {
			return with(answer, "opaqueContent", textForm(s))
		}, 500},
		{partNSID, "MIME type of the clear content", 1, 255, func(s string) map[string]any {
			return with(answer, "clearContent", with(blobForm("image/bmp"), "mimeType", s))
		}, 2000},
		{partNSID, "MIME type of the opaque content", 1, 255, func(s string) map[string]any {
			return with(answer, "opaqueContent", with(blobForm("image/bmp"), "mimeType", s))
		}, 2000},
		{toolsNSID, "MIME type of a tool's schema", 1, 255, func(s string) map[string]any {
			return withTool("schema", with(blobForm("image/bmp"), "mimeType", s))
		}, 2000},
		{partNSID, "name of the file of the clear content", 1, 255, func(s string) map[string]any {
			return with(answer, "clearContent", with(blobForm("image/bmp"), "name", s))
		}, 2000},
		{partNSID, "name of the file of the opaque content", 1, 255, func(s string) map[string]any {
			return with(answer, "opaqueContent", with(blobForm("image/bmp"), "name", s))
		}, 2000},
		{toolsNSID, "name of the file of a tool's schema", 1, 255, func(s string) map[string]any {
			return withTool("schema", with(blobForm("image/bmp"), "name", s))
		}, 2000},
		{toolsNSID, "name of a tool", 0, 256, func(s string) map[string]any { return withTool("name", s) }, 2000},
		{toolsNSID, "description of a tool", 0, 20480, func(s string) map[string]any { return withTool("description", s) }, 500},
		{toolsNSID, "text of a tool's schema", 0, 20480, func(s string) map[string]any { return withTool("schema", textForm(s)) }, 500},
	} {
		t.Run(fmt.Sprintf("accepts %v %v exactly when of %v to %v bytes", f.nsid, f.field, f.minBytes, f.maxBytes), func(t *testing.T) {
			hegel.Test(t, func(ht *hegel.T) {
				s := hegel.Draw(ht, anyText(f.maxBytes))
				err := validate(ht, v, f.nsid, f.set(s))
				within := len(s) >= f.minBytes && len(s) <= f.maxBytes
				ht.Event(fmt.Sprintf("within the limits: %v", within))
				if within && err != nil {
					ht.Fatalf("%q (%v bytes) was rejected: %v", s, len(s), err)
				}
				if !within && err == nil {
					ht.Fatalf("%q (%v bytes) was accepted", s, len(s))
				}
			}, hegel.WithTestCases(f.cases))
		})
	}

	t.Run("accepts a tool set exactly when every tool in it is valid, wherever a faulty one is", func(t *testing.T) {
		hegel.Test(t, func(ht *hegel.T) {
			tools := hegel.Draw(ht, hegel.Lists(offeredTools()).MaxSize(40))
			list := []any{}
			var faults []string
			for i, tool := range tools {
				list = append(list, tool.tool)
				if tool.fault != "" {
					faults = append(faults, fmt.Sprintf("tool %v: %v", i, tool.fault))
				}
			}
			err := validate(ht, v, toolsNSID, with(toolSet, "tools", list))
			ht.Event(fmt.Sprintf("faulty tools: %v", min(len(faults), 2)))
			if len(faults) == 0 && err != nil {
				ht.Fatalf("a set of %v valid tools was rejected: %v", len(list), err)
			}
			if len(faults) > 0 && err == nil {
				ht.Fatalf("a set of %v tools was accepted, with %v", len(list), faults)
			}
		}, hegel.WithTestCases(2000))
	})
}

func TestNewValidator(t *testing.T) {
	t.Run("loads the embedded Lexicons, from a directory without Lexicon files", func(t *testing.T) {
		record := readExample(t, assistantNSID, "assistant.json")
		t.Chdir(t.TempDir())

		v := newValidator(t)
		is.NotError(t, validate(t, v, assistantNSID, record))
	})

	t.Run("resolves the strong links in a part without the network, from a directory without Lexicon files", func(t *testing.T) {
		record := readExample(t, partNSID, "06-tool-result-failed.json")
		t.Chdir(t.TempDir())

		v := newValidator(t)
		is.NotError(t, validate(t, v, partNSID, record))
		is.True(t, validate(t, v, partNSID, with(record, "model", map[string]any{"uri": record["conversation"]})) != nil, "a strong link without cid was accepted")
	})
}

func TestNewValidatorFromDir(t *testing.T) {
	t.Run("loads the Lexicons in a directory", func(t *testing.T) {
		v, err := lexicons.NewValidatorFromDir("org")
		is.NotError(t, err)
		is.NotError(t, validate(t, v, assistantNSID, readExample(t, assistantNSID, "assistant.json")))
	})

	// The planted faults are tested through a directory, so it must give the same verdicts as the embedded Lexicons.
	t.Run("agrees with the embedded Lexicons on every record case", func(t *testing.T) {
		fromDir, err := lexicons.NewValidatorFromDir("org")
		is.NotError(t, err)
		embedded := newValidator(t)
		for _, c := range recordCases(t) {
			is.Equal(t, validate(t, embedded, c.nsid, c.record) == nil, validate(t, fromDir, c.nsid, c.record) == nil, c.name)
		}
	})

	t.Run("resolves the strong links in a part, from a directory without the atproto Lexicons", func(t *testing.T) {
		v, err := lexicons.NewValidatorFromDir("org")
		is.NotError(t, err)
		record := readExample(t, partNSID, "06-tool-result-failed.json")
		is.NotError(t, validate(t, v, partNSID, record))
		is.True(t, validate(t, v, partNSID, with(record, "model", map[string]any{"uri": record["conversation"]})) != nil, "a strong link without cid was accepted")
	})

	t.Run("uses the directory's own copy of an atproto Lexicon", func(t *testing.T) {
		dir := t.TempDir()
		is.NotError(t, os.CopyFS(filepath.Join(dir, "org"), os.DirFS("org")))
		path := filepath.Join(dir, "com", "atproto", "repo", "strongRef.json")
		is.NotError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		is.NotError(t, os.WriteFile(path, []byte(`{"lexicon": 1, "id": "com.atproto.repo.strongRef", "defs": {"main": {"type": "object", "required": ["uri"], "properties": {"uri": {"type": "string", "format": "at-uri"}}}}}`), 0o644))

		v, err := lexicons.NewValidatorFromDir(dir)
		is.NotError(t, err)
		record := readExample(t, partNSID, "06-tool-result-failed.json")
		is.NotError(t, validate(t, v, partNSID, with(record, "model", map[string]any{"uri": record["conversation"]})))
	})

	t.Run("errors on a Lexicon that does not load", func(t *testing.T) {
		dir := t.TempDir()
		err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{"lexicon": 1, "id": "org.samsin.alpha.broken", "defs": {"main": {"type": "nonsense"}}}`), 0o644)
		is.NotError(t, err)

		_, err = lexicons.NewValidatorFromDir(dir)
		is.True(t, err != nil)
	})

	t.Run("errors on a directory that does not exist", func(t *testing.T) {
		_, err := lexicons.NewValidatorFromDir(filepath.Join(t.TempDir(), "nonexistent"))
		is.True(t, err != nil)
	})
}

// TestLexicons checks the Lexicons as a set.
func TestLexicons(t *testing.T) {
	files := readLexiconFiles(t, "org")

	t.Run("every file loads on its own, and its id matches its path", func(t *testing.T) {
		is.True(t, len(files) > 0, "no Lexicon files found")
		for _, f := range files {
			catalog := lexicon.NewBaseCatalog()
			is.NotError(t, catalog.AddSchemaFile(f.schema), f.path)
			is.Equal(t, strings.ReplaceAll(f.id, ".", "/")+".json", filepath.ToSlash(f.path))
		}
	})

	t.Run("every reference resolves", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		for _, f := range files {
			for _, ref := range refs(f.id, f.raw) {
				_, err := catalog.Resolve(ref)
				is.NotError(t, err, f.path)
			}
		}
	})

	// This shows that the check above would catch a broken reference.
	t.Run("the reference check finds a reference that does not resolve", func(t *testing.T) {
		dir := t.TempDir()
		err := os.WriteFile(filepath.Join(dir, "thing.json"), []byte(`{
			"lexicon": 1,
			"id": "org.samsin.alpha.thing",
			"defs": {"main": {"type": "record", "key": "tid", "record": {"type": "object", "properties": {
				"a": {"type": "ref", "ref": "#nonexistent"},
				"b": {"type": "union", "refs": ["org.samsin.alpha.nonexistent"]}
			}}}}
		}`), 0o644)
		is.NotError(t, err)

		catalog := newCatalog(t, dir)
		var unresolved []string
		for _, f := range readLexiconFiles(t, dir) {
			for _, ref := range refs(f.id, f.raw) {
				if _, err := catalog.Resolve(ref); err != nil {
					unresolved = append(unresolved, ref)
				}
			}
		}
		slices.Sort(unresolved)
		is.EqualSlice(t, []string{"org.samsin.alpha.nonexistent", "org.samsin.alpha.thing#nonexistent"}, unresolved)
	})

	t.Run("every collection in a Space type is a record Lexicon", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		for _, f := range files {
			if f.mainType != "space" {
				continue
			}
			space, ok := resolve(t, catalog, f.id).(lexicon.SchemaSpace)
			is.True(t, ok, f.id)
			for _, c := range space.Collections {
				_, ok := resolve(t, catalog, c).(lexicon.SchemaRecord)
				is.True(t, ok, c+" is not a record Lexicon")
			}
		}
	})

	// With one Space type, every record belongs in it. When there are more, a record may belong in any of them,
	// and this test still holds; a record Lexicon that is meant to live outside any Space would need an exception.
	t.Run("every record Lexicon is in a Space type", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		var collections []string
		for _, f := range files {
			if f.mainType == "space" {
				collections = append(collections, resolve(t, catalog, f.id).(lexicon.SchemaSpace).Collections...)
			}
		}
		for _, f := range files {
			if f.mainType == "record" {
				is.True(t, slices.Contains(collections, f.id), f.id+" is in no Space type")
			}
		}
	})

	// The keys and the choices in each union are written out here, as the limits are in [recordCases], because no record
	// case catches a change to them: Validate is given no record key, and an open union accepts any member whose $type
	// no loaded Lexicon defines, and checks one that a loaded Lexicon defines against that definition, listed or not.
	t.Run("every record and Space type has the agreed key, and every union the agreed choices", func(t *testing.T) {
		// keys by Lexicon, empty for one that only holds definitions for others to refer to.
		keys := map[string]string{
			"org.samsin.alpha.space.assistant": "tid",
			assistantNSID:                      "literal:self",
			personaNSID:                        "literal:self",
			modelNSID:                          "tid",
			conversationMetaNSID:               "tid",
			partNSID:                           "tid",
			toolsNSID:                          "tid",
			defsNSID:                           "",
		}
		contentForms := []string{defsNSID + "#text", defsNSID + "#blob"}
		unions := map[string][]string{
			partNSID + ".main.record.properties.kind":          {"#message", "#thought", "#toolCall", "#toolResult"},
			partNSID + ".main.record.properties.clearContent":  contentForms,
			partNSID + ".main.record.properties.opaqueContent": contentForms,
			toolsNSID + ".tool.properties.schema":              contentForms,
		}

		var ids []string
		found := map[string][]string{}
		var findUnions func(path string, node any)
		findUnions = func(path string, node any) {
			n, ok := node.(map[string]any)
			if !ok {
				return
			}
			if n["type"] == "union" {
				found[path] = []string{}
				for _, ref := range n["refs"].([]any) {
					found[path] = append(found[path], ref.(string))
				}
				_, hasClosed := n["closed"]
				is.True(t, !hasClosed, path+" is closed")
			}
			for name, child := range n {
				findUnions(path+"."+name, child)
			}
		}
		for _, f := range files {
			ids = append(ids, f.id)
			defs := f.raw["defs"].(map[string]any)
			main, hasMain := defs["main"].(map[string]any)
			if keys[f.id] == "" {
				is.True(t, !hasMain, f.id+" has a main definition")
			} else {
				is.Equal(t, any(keys[f.id]), main["key"], f.id+" key")
			}
			findUnions(f.id, defs)
		}
		is.EqualSlice(t, slices.Sorted(maps.Keys(keys)), slices.Sorted(slices.Values(ids)))
		is.EqualSlice(t, slices.Sorted(maps.Keys(unions)), slices.Sorted(maps.Keys(found)))
		for name, refs := range unions {
			is.EqualSlice(t, refs, found[name], name)
		}
	})

	// A record type whose fields are all plain has one example with every field. One with a union field cannot show
	// every choice in one record. So the examples of a record type together show every field, every choice in each
	// union, and every field of each choice and of each object in a list. They also show every optional field left out.
	// What the schema allows and nobody has a use for is not shown, and is listed here.
	t.Run("every record Lexicon has an example with only the required fields, and examples with every field", func(t *testing.T) {
		// minimalExtra fields in the minimal example, which a samsin rule requires and the schema cannot: a part has
		// clear content, opaque content, or both.
		minimalExtra := map[string][]string{partNSID: {"clearContent"}}
		// withoutUse are the paths that no example shows. Opaque data comes from a provider and not from a file, so its
		// blob has no name of one. The schema allows it, since every blob beside a record has the same form.
		withoutUse := map[string][]string{partNSID: {"opaqueContent as " + defsNSID + "#blob.name"}}

		catalog := newCatalog(t, "org")
		for _, f := range files {
			if f.mainType != "record" {
				continue
			}
			record := resolve(t, catalog, f.id).(lexicon.SchemaRecord).Record
			required := slices.Sorted(slices.Values(slices.Concat([]string{"$type"}, record.Required, minimalExtra[f.id])))
			every := slices.Sorted(slices.Values(append([]string{"$type"}, slices.Collect(maps.Keys(record.Properties))...)))

			paths, err := filepath.Glob(filepath.Join(examplesDir, f.id, "*.json"))
			is.NotError(t, err)
			var examples []map[string]any
			for _, path := range paths {
				examples = append(examples, readJSON(t, path))
			}

			var hasMinimal, hasFull bool
			for _, example := range examples {
				fields := slices.Sorted(maps.Keys(example))
				hasMinimal = hasMinimal || slices.Equal(fields, required)
				hasFull = hasFull || slices.Equal(fields, every)
			}
			is.True(t, hasMinimal, fmt.Sprintf("add an example under %v with only the fields %v", filepath.Join(examplesDir, f.id), required))

			hasUnion := slices.ContainsFunc(slices.Collect(maps.Values(record.Properties)), func(def lexicon.SchemaDef) bool {
				_, ok := def.Inner.(lexicon.SchemaUnion)
				return ok
			})
			is.True(t, hasFull || hasUnion, fmt.Sprintf("add an example under %v with every field %v", filepath.Join(examplesDir, f.id), every))

			shown := map[string]bool{}
			for _, example := range examples {
				showPaths(t, catalog, f.id, "", record, example, shown)
			}
			is.True(t, len(shown) >= len(record.Properties), f.id+": the fields were not walked")
			for _, path := range withoutUse[f.id] {
				isShown, ok := shown[path]
				is.True(t, ok, fmt.Sprintf("%v has no %v", f.id, path))
				is.True(t, !isShown, fmt.Sprintf("an example under %v has %v, which nobody has a use for", filepath.Join(examplesDir, f.id), path))
				delete(shown, path)
			}
			for _, path := range slices.Sorted(maps.Keys(shown)) {
				is.True(t, shown[path], fmt.Sprintf("add an example under %v with %v", filepath.Join(examplesDir, f.id), path))
			}
		}
	})

	// This shows that the check above would catch what no example shows.
	t.Run("the example check finds the fields and choices that no example shows", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		record := resolve(t, catalog, toolsNSID).(lexicon.SchemaRecord).Record
		missing := func(tools ...any) []string {
			shown := map[string]bool{}
			showPaths(t, catalog, toolsNSID, "", record, map[string]any{"createdAt": "2026-12-21T09:31:10.000Z", "tools": tools}, shown)
			var paths []string
			for path, ok := range shown {
				if !ok {
					paths = append(paths, path)
				}
			}
			slices.Sort(paths)
			return paths
		}

		full := map[string]any{"name": "get_frost_dates", "description": "Get the frost dates.", "schema": textForm("{}")}
		is.EqualSlice(t, []string{
			"tools[].description left out",
			"tools[].schema as " + defsNSID + "#blob",
			"tools[].schema as " + defsNSID + "#blob.blob",
			"tools[].schema as " + defsNSID + "#blob.mimeType",
			"tools[].schema as " + defsNSID + "#blob.name",
			"tools[].schema as " + defsNSID + "#blob.name left out",
		}, missing(full))
		is.EqualSlice(t, []string{
			"tools[].description",
			"tools[].schema as " + defsNSID + "#blob.name",
			"tools[].schema as " + defsNSID + "#text",
			"tools[].schema as " + defsNSID + "#text.text",
		}, missing(map[string]any{"name": "draw_bed_plan", "schema": blobForm("application/json")}))
		is.Equal(t, 0, len(missing(full,
			map[string]any{"name": "draw_bed_plan", "schema": blobForm("application/json")},
			map[string]any{"name": "draw_bed_plan", "schema": with(blobForm("application/json"), "name", "bed-plan.json")})))
	})

	// The part examples tell one small conversation, in the order of their file names, and link to each other and to
	// the other examples by address and content hash, as records in one assistant Space would.
	t.Run("the part examples form one chain, and every link names an example", func(t *testing.T) {
		addresses := map[string]string{
			filepath.Join(assistantNSID, "assistant.json"):        spaceAddress(assistantNSID, "self"),
			filepath.Join(personaNSID, "persona.json"):            spaceAddress(personaNSID, "self"),
			filepath.Join(modelNSID, "brain.json"):                spaceAddress(modelNSID, "3n56a424bc22b"),
			filepath.Join(modelNSID, "local-model.json"):          spaceAddress(modelNSID, "3n56a46uu422b"),
			filepath.Join(toolsNSID, "allotment.json"):            spaceAddress(toolsNSID, "3n56a4dngw22b"),
			filepath.Join(conversationMetaNSID, "titled.json"):    spaceAddress(conversationMetaNSID, "3n56a5tdd222b"),
			filepath.Join(partNSID, "01-message.json"):            spaceAddress(partNSID, "3n56a64uio22b"),
			filepath.Join(partNSID, "02-message-image.json"):      spaceAddress(partNSID, "3n56a6aokw22b"),
			filepath.Join(partNSID, "03-thought.json"):            spaceAddress(partNSID, "3n56a6bt6s22b"),
			filepath.Join(partNSID, "04-tool-call.json"):          spaceAddress(partNSID, "3n56a6dk4m22b"),
			filepath.Join(partNSID, "05-tool-call-blob.json"):     spaceAddress(partNSID, "3n56a6dn6b22b"),
			filepath.Join(partNSID, "06-tool-result-failed.json"): spaceAddress(partNSID, "3n56a6ein622b"),
			filepath.Join(partNSID, "07-tool-result.json"):        spaceAddress(partNSID, "3n56a6fh5q22b"),
			filepath.Join(partNSID, "08-message.json"):            spaceAddress(partNSID, "3n56a6k7qk22b"),
			filepath.Join(partNSID, "09-message-long.json"):       spaceAddress(partNSID, "3n56a7mc3s22b"),
			filepath.Join(partNSID, "10-message.json"):            spaceAddress(partNSID, "3n56a7mkw222b"),
		}
		byAddress := map[string]string{}
		for name, address := range addresses {
			byAddress[address] = name
		}

		// checkLink that the address names an example in one of the collections, and the content hash, if given, is
		// that example's.
		checkLink := func(path, field, address, cid string, collections ...string) {
			t.Helper()
			name, ok := byAddress[address]
			is.True(t, ok, fmt.Sprintf("%v: %v names %v, which is no example", path, field, address))
			is.True(t, slices.Contains(collections, filepath.Dir(name)), fmt.Sprintf("%v: %v names %v", path, field, name))
			if cid != "" {
				is.Equal(t, recordCID(t, readFile(t, filepath.Join(examplesDir, name))), cid, fmt.Sprintf("%v: the content hash in %v", path, field))
			}
		}

		paths, err := filepath.Glob(filepath.Join(examplesDir, partNSID, "*.json"))
		is.NotError(t, err)
		slices.Sort(paths)
		for i, path := range paths {
			name, err := filepath.Rel(examplesDir, path)
			is.NotError(t, err)
			_, ok := addresses[name]
			is.True(t, ok, name+" has no address in this test")

			part := readJSON(t, path)
			parent, hasParent := part["parent"].(map[string]any)
			if i == 0 {
				is.True(t, !hasParent, path+": the first part has a parent")
			} else {
				is.True(t, hasParent, path+": has no parent")
				is.Equal(t, addresses[filepath.Join(partNSID, filepath.Base(paths[i-1]))], parent["uri"].(string), path+": the parent is not the part before")
				checkLink(path, "parent", parent["uri"].(string), parent["cid"].(string), partNSID)
			}

			checkLink(path, "conversation", part["conversation"].(string), "", conversationMetaNSID)
			checkLink(path, "by", part["by"].(string), "", assistantNSID, personaNSID)
			model := part["model"].(map[string]any)
			checkLink(path, "model", model["uri"].(string), model["cid"].(string), modelNSID)
			tools, hasTools := part["tools"].(map[string]any)
			if hasTools {
				checkLink(path, "tools", tools["uri"].(string), tools["cid"].(string), toolsNSID)
			}
			kind := part["kind"].(map[string]any)
			if kind["$type"] == partNSID+"#toolCall" && hasTools {
				set := readJSON(t, filepath.Join(examplesDir, byAddress[tools["uri"].(string)]))
				is.True(t, slices.ContainsFunc(set["tools"].([]any), func(tool any) bool {
					return tool.(map[string]any)["name"] == kind["name"]
				}), path+": the tool called is not in the set")
			}
			if call, ok := kind["call"].(map[string]any); ok {
				checkLink(path, "call", call["uri"].(string), call["cid"].(string), partNSID)
				callPath := filepath.Join(examplesDir, byAddress[call["uri"].(string)])
				is.True(t, slices.Index(paths, callPath) < i, path+": the call comes after its result")
				callPart := readJSON(t, callPath)
				is.Equal(t, any(partNSID+"#toolCall"), callPart["kind"].(map[string]any)["$type"], path+": the call is not a tool call")
				is.Equal(t, callPart["model"].(map[string]any)["uri"], model["uri"], path+": the result names another model than its call")
				callTools, _ := callPart["tools"].(map[string]any)
				is.Equal(t, callTools["uri"], tools["uri"], path+": the result names another tool set than its call")
				is.Equal(t, callPart["by"], part["by"], path+": the result is by another participant than its call")
			}

			// A part by the person names a model from human, and a part by the assistant another. The assistant is
			// offered tools throughout this conversation, so each of its parts names a tool set, and the person's do not.
			modelExample := readJSON(t, filepath.Join(examplesDir, byAddress[model["uri"].(string)]))
			isPerson := filepath.Dir(byAddress[part["by"].(string)]) == personaNSID
			is.Equal(t, isPerson, modelExample["provider"] == "human", path+": by and model disagree about who wrote it")
			is.Equal(t, isPerson, !hasTools, path+": in this conversation, the parts by the assistant name a tool set, and the parts by the person do not")
		}
	})

	t.Run("every example directory is named for a record Lexicon, and its records carry that $type", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		dirs, err := os.ReadDir(examplesDir)
		is.NotError(t, err)
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			_, ok := resolve(t, catalog, d.Name()).(lexicon.SchemaRecord)
			is.True(t, ok, d.Name()+" is not a record Lexicon")

			paths, err := filepath.Glob(filepath.Join(examplesDir, d.Name(), "*.json"))
			is.NotError(t, err)
			is.True(t, len(paths) > 0, d.Name()+" has no examples")
			for _, path := range paths {
				is.Equal(t, any(d.Name()), readJSON(t, path)["$type"], path)
			}
		}
	})

	// Each fault loosens one constraint in a copy of the Lexicons: it drops a required field, raises a maximum or lowers
	// a minimum by one, or drops a format, enum, const, or blob accept list. At least one record case that must be
	// rejected is then accepted, and every case that must be accepted still is. Constraints of other kinds are not
	// planted; add them to [plantFaults] when a Lexicon uses them. Faults are planted in the atproto Lexicons that the
	// samsin Lexicons refer to as well, through a copy in the directory, which takes the place of the embedded one.
	t.Run("every planted fault makes a record case fail", func(t *testing.T) {
		cases := recordCases(t)
		atprotoFiles := readLexiconFiles(t, filepath.Join("..", "atprotolex", "com"))
		for _, f := range slices.Concat(files, atprotoFiles) {
			for _, fault := range plantFaults(t, f.raw) {
				t.Run(f.id+": "+fault.description, func(t *testing.T) {
					dir := t.TempDir()
					write := func(rel string, b []byte) {
						path := filepath.Join(dir, rel)
						is.NotError(t, os.MkdirAll(filepath.Dir(path), 0o755))
						is.NotError(t, os.WriteFile(path, b, 0o644))
					}
					for _, g := range files {
						b := g.bytes
						if g.path == f.path {
							b = fault.lexicon
						}
						write(g.rel, b)
					}
					if slices.ContainsFunc(atprotoFiles, func(g lexiconFile) bool { return g.path == f.path }) {
						write(f.rel, fault.lexicon)
					}

					v, err := lexicons.NewValidatorFromDir(dir)
					is.NotError(t, err)

					var caughtBy []string
					for _, c := range cases {
						err := validate(t, v, c.nsid, c.record)
						if c.valid {
							is.NotError(t, err, c.name)
						} else if err == nil {
							caughtBy = append(caughtBy, c.name)
						}
					}
					is.True(t, len(caughtBy) > 0, "no record case catches this fault")
					t.Log("caught by:", strings.Join(caughtBy, "; "))
				})
			}
		}
	})
}

// recordCase is a record that must be accepted or rejected. A rejected one breaks exactly one rule.
type recordCase struct {
	name   string
	nsid   string
	record map[string]any
	valid  bool
}

// recordCases for the record Lexicons. The required fields and the limits are written out here, not read from the
// Lexicon files: they are the second record of what was agreed, so a changed Lexicon fails a case.
func recordCases(t *testing.T) []recordCase {
	t.Helper()

	assistant := readExample(t, assistantNSID, "assistant.json")
	persona := readExample(t, personaNSID, "persona.json")
	model := readExample(t, modelNSID, "local-model.json")
	conversationMeta := readExample(t, conversationMetaNSID, "titled.json")
	tools := readExample(t, toolsNSID, "allotment.json")
	answer := readExample(t, partNSID, "08-message.json")

	var cases []recordCase
	accept := func(nsid, name string, record map[string]any) {
		cases = append(cases, recordCase{name: nsid + " accepts " + name, nsid: nsid, record: record, valid: true})
	}
	reject := func(nsid, name string, record map[string]any) {
		cases = append(cases, recordCase{name: nsid + " rejects " + name, nsid: nsid, record: record, valid: false})
	}

	for _, r := range []struct {
		nsid             string
		record           map[string]any
		required, fields []string
	}{
		{assistantNSID, assistant, []string{"name", "createdAt"}, []string{"name", "createdAt"}},
		{personaNSID, persona, []string{"name", "createdAt"}, []string{"name", "createdAt"}},
		{partNSID, answer, []string{"conversation", "by", "model", "kind", "createdAt"}, []string{"conversation", "parent", "by", "model", "tools", "kind", "clearContent", "opaqueContent", "createdAt"}},
		{modelNSID, model, []string{"name", "provider", "createdAt"}, []string{"name", "displayName", "provider", "createdAt"}},
		{conversationMetaNSID, conversationMeta, []string{"createdAt"}, []string{"title", "createdAt"}},
		{toolsNSID, tools, []string{"tools", "createdAt"}, []string{"tools", "createdAt"}},
	} {
		for _, field := range r.required {
			reject(r.nsid, "a record without "+field, without(r.record, field))
		}

		for _, field := range r.fields {
			reject(r.nsid, field+" as a number", with(r.record, field, 42))
			reject(r.nsid, field+" as null", with(r.record, field, nil))
		}

		for _, createdAt := range []string{"2026-12-21T09:30:00Z", "2026-12-21T09:30:00.123456Z", "2026-12-21T10:30:00+01:00"} {
			accept(r.nsid, "createdAt "+createdAt, with(r.record, "createdAt", createdAt))
		}
		for _, createdAt := range []string{"", "yesterday", "2026-12-21", "2026-12-21T09:30:00", "2026-12-21 09:30:00Z", "2026-13-21T09:30:00Z"} {
			reject(r.nsid, fmt.Sprintf("createdAt %q", createdAt), with(r.record, "createdAt", createdAt))
		}
	}

	for _, f := range []struct {
		nsid                   string
		record                 map[string]any
		field                  string
		maxGraphemes, maxBytes int
	}{
		{assistantNSID, assistant, "name", 64, 640},
		{personaNSID, persona, "name", 64, 640},
		{modelNSID, model, "displayName", 64, 640},
		{conversationMetaNSID, conversationMeta, "title", 128, 1280},
	} {
		g, b := f.maxGraphemes, f.maxBytes
		accept(f.nsid, fmt.Sprintf("%v of %v graphemes and %v bytes", f.field, g, g), with(f.record, f.field, text(t, g, g)))
		accept(f.nsid, fmt.Sprintf("%v of %v graphemes and %v bytes", f.field, g, b), with(f.record, f.field, text(t, b, g)))
		reject(f.nsid, fmt.Sprintf("%v of %v graphemes and %v bytes", f.field, g+1, g+1), with(f.record, f.field, text(t, g+1, g+1)))
		reject(f.nsid, fmt.Sprintf("%v of %v graphemes and %v bytes", f.field, g, b+1), with(f.record, f.field, text(t, b+1, g)))
		reject(f.nsid, fmt.Sprintf("%v of 1 grapheme and %v bytes", f.field, b+1), with(f.record, f.field, text(t, b+1, 1)))
	}

	for _, f := range []struct {
		field    string
		maxBytes int
	}{
		{"name", 256},
		{"provider", 128},
	} {
		accept(modelNSID, fmt.Sprintf("%v of %v bytes", f.field, f.maxBytes), with(model, f.field, strings.Repeat("x", f.maxBytes)))
		reject(modelNSID, fmt.Sprintf("%v of %v bytes", f.field, f.maxBytes+1), with(model, f.field, strings.Repeat("x", f.maxBytes+1)))
	}

	// The known providers are a suggestion, and a provider not on the list is accepted.
	for _, provider := range []string{"human", "anthropic", "openai", "google", "local", "llama-farm-in-the-shed"} {
		accept(modelNSID, "provider "+provider, with(model, "provider", provider))
	}

	cases = append(cases, partCases(t)...)
	cases = append(cases, toolsCases(t)...)

	return cases
}

// partCases for the part, which has more to it than the other record types.
func partCases(t *testing.T) []recordCase {
	t.Helper()

	first := readExample(t, partNSID, "01-message.json")
	thought := readExample(t, partNSID, "03-thought.json")
	call := readExample(t, partNSID, "04-tool-call.json")
	failed := readExample(t, partNSID, "06-tool-result-failed.json")
	answer := readExample(t, partNSID, "08-message.json")

	var cases []recordCase
	accept := func(name string, record map[string]any) {
		cases = append(cases, recordCase{name: partNSID + " accepts " + name, nsid: partNSID, record: record, valid: true})
	}
	reject := func(name string, record map[string]any) {
		cases = append(cases, recordCase{name: partNSID + " rejects " + name, nsid: partNSID, record: record, valid: false})
	}

	// withKind sets a field of the kind, in a copy of the record.
	withKind := func(record map[string]any, field string, value any) map[string]any {
		return with(record, "kind", with(record["kind"].(map[string]any), field, value))
	}
	withoutKind := func(record map[string]any, field string) map[string]any {
		return with(record, "kind", without(record["kind"].(map[string]any), field))
	}

	accept("a part without a parent, as the first part of a conversation", first)

	// conversation and by are addresses, of either kind.
	for _, field := range []string{"conversation", "by"} {
		accept(field+" as a repository address", with(answer, field, "at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.meta/3n56a5tdd222b"))
		accept(field+" as a repository address with a handle", with(answer, field, "at://robin.example.com/org.samsin.alpha.conversation.meta/3n56a5tdd222b"))
		accept(field+" as a Space address", with(answer, field, "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.assistant/self"))
		for _, address := range []string{
			"",
			"did:plc:k3m7q2xw5vjd4nrf6tyhb2lc",
			"https://example.com/org.samsin.alpha.conversation.meta/3n56a5tdd222b",
			"at:/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.meta/3n56a5tdd222b",
			"at://not a did/org.samsin.alpha.conversation.meta/3n56a5tdd222b",
			"at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc",
		} {
			reject(fmt.Sprintf("%v %q, which is not an address", field, address), with(answer, field, address))
		}
	}

	accept("a part by an assistant without tools, as when none were on offer", without(answer, "tools"))

	// model, tools, parent, and a tool result's call are strong links: an address and a content hash.
	strongLinks := []struct {
		name   string
		record map[string]any
		get    func(map[string]any) map[string]any
		set    func(map[string]any, any) map[string]any
	}{
		{"model", answer, func(r map[string]any) map[string]any { return r["model"].(map[string]any) }, func(r map[string]any, v any) map[string]any { return with(r, "model", v) }},
		{"tools", answer, func(r map[string]any) map[string]any { return r["tools"].(map[string]any) }, func(r map[string]any, v any) map[string]any { return with(r, "tools", v) }},
		{"parent", answer, func(r map[string]any) map[string]any { return r["parent"].(map[string]any) }, func(r map[string]any, v any) map[string]any { return with(r, "parent", v) }},
		{"call", failed, func(r map[string]any) map[string]any { return r["kind"].(map[string]any)["call"].(map[string]any) }, func(r map[string]any, v any) map[string]any { return withKind(r, "call", v) }},
	}
	for _, l := range strongLinks {
		link := l.get(l.record)
		accept(l.name+" with a repository address", l.set(l.record, with(link, "uri", "at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.model/3n56a46uu422b")))
		reject(l.name+" without uri", l.set(l.record, without(link, "uri")))
		reject(l.name+" without cid", l.set(l.record, without(link, "cid")))
		reject(l.name+" with a uri that is not an address", l.set(l.record, with(link, "uri", "https://example.com/model")))
		reject(l.name+" with a cid that is not a content hash", l.set(l.record, with(link, "cid", "not-a-cid!")))
		reject(l.name+" with a cid of the old version 0", l.set(l.record, with(link, "cid", "QmYwAPJzv5CZsnA625s3Xf2nemtYgPpHdWEz79ojWnPbdG")))
		reject(l.name+" as an address alone", l.set(l.record, link["uri"]))
	}

	// The four kinds.
	for _, file := range []string{"01-message.json", "03-thought.json", "04-tool-call.json", "07-tool-result.json"} {
		r := readExample(t, partNSID, file)
		accept(fmt.Sprintf("the kind %v", r["kind"].(map[string]any)["$type"]), r)
	}
	reject("a tool call without name", withoutKind(call, "name"))
	reject("a tool call with name as a number", withKind(call, "name", 42))
	accept("a tool call with a name of 256 bytes", withKind(call, "name", strings.Repeat("x", 256)))
	reject("a tool call with a name of 257 bytes", withKind(call, "name", strings.Repeat("x", 257)))
	reject("a tool result without call", withoutKind(failed, "call"))
	accept("a tool result with failed true", withKind(failed, "failed", true))
	accept("a tool result with failed false", withKind(failed, "failed", false))
	accept("a tool result without failed", withoutKind(failed, "failed"))
	for _, value := range []any{"true", 1, 0, nil} {
		reject(fmt.Sprintf("a tool result with failed %#v, which is not a boolean", value), withKind(failed, "failed", value))
	}

	// The two forms, for both kinds of content.
	for _, field := range []string{"clearContent", "opaqueContent"} {
		accept(field+" as text", with(answer, field, textForm("Sow broad beans in March.")))
		accept(field+" as a blob", with(answer, field, blobForm("application/octet-stream")))
		accept(field+" as text of 20,480 bytes", with(answer, field, textForm(strings.Repeat("x", 20480))))
		reject(field+" as text of 20,481 bytes", with(answer, field, textForm(strings.Repeat("x", 20481))))
		reject(field+" as text without text", with(answer, field, without(textForm(""), "text")))
		reject(field+" as text with text as a number", with(answer, field, textForm(42)))
		reject(field+" as a blob without blob", with(answer, field, without(blobForm("image/png"), "blob")))
		reject(field+" as a blob with blob as a link to a record", with(answer, field, with(blobForm("image/png"), "blob", map[string]any{"$link": "bafkreicwyfdj2up3jeci2bjqc7fgvd24v2wruutsdlhsfoehlnbj5pplni"})))
		for _, c := range slices.Concat(mimeTypeCases(), nameCases()) {
			cases = append(cases, recordCase{name: fmt.Sprintf("%v %v as a blob %v", partNSID, field, c.name), nsid: partNSID, record: with(answer, field, c.form), valid: c.valid})
		}
		reject(field+" without $type", with(answer, field, without(textForm("Sow broad beans in March."), "$type")))
		reject(field+" as a string", with(answer, field, "Sow broad beans in March."))
	}
	for _, mimeType := range []string{"image/jpeg", "image/png", "audio/ogg", "video/mp4", "application/json", "text/markdown", "application/pdf", "application/x-seed-catalogue", "not a MIME type"} {
		accept("a blob of "+mimeType, with(answer, "clearContent", blobForm(mimeType)))
	}
	image := blobForm("image/png")
	inside := image["blob"].(map[string]any)
	reject("a blob with an empty MIME type inside it", with(answer, "clearContent", with(image, "blob", with(inside, "mimeType", ""))))
	reject("a blob without a MIME type inside it", with(answer, "clearContent", with(image, "blob", without(inside, "mimeType"))))

	// The unions are open, so that kinds and forms can be added later. A $type that no loaded Lexicon defines is
	// accepted without being checked, whether it is a new kind, another app's, or a misspelt one. A $type that a loaded
	// Lexicon defines is checked against that definition, whether or not the union lists it.
	accept("a kind the schema does not know", with(answer, "kind", map[string]any{"$type": partNSID + "#summary"}))
	accept("a kind of another app", with(answer, "kind", map[string]any{"$type": "com.example.kind", "anything": 42}))
	accept("a misspelt tool call without name", with(answer, "kind", map[string]any{"$type": partNSID + "#toolcall"}))
	accept("a tool call without name, with $type in the short form", with(answer, "kind", map[string]any{"$type": "#toolCall"}))
	accept("a kind that is the text form", with(answer, "kind", textForm("Sow broad beans in March.")))
	reject("a kind that is the text form without text", with(answer, "kind", without(textForm(""), "text")))
	reject("a kind that is a record type, even a whole valid record", with(answer, "kind", readExample(t, assistantNSID, "assistant.json")))
	reject("a kind without $type", with(answer, "kind", map[string]any{"name": "get_frost_forecast"}))
	reject("a kind with $type as a number", with(answer, "kind", map[string]any{"$type": 42}))
	accept("clear content of a form the schema does not know", with(answer, "clearContent", map[string]any{"$type": defsNSID + "#video"}))
	accept("opaque content of a form the schema does not know", with(thought, "opaqueContent", map[string]any{"$type": "com.example.sealed", "data": "x"}))

	return cases
}

// toolsCases for the tool set, whose tools are objects in a list.
func toolsCases(t *testing.T) []recordCase {
	t.Helper()

	set := readExample(t, toolsNSID, "allotment.json")
	tools := set["tools"].([]any)
	tool := tools[0].(map[string]any)

	var cases []recordCase
	accept := func(name string, record map[string]any) {
		cases = append(cases, recordCase{name: toolsNSID + " accepts " + name, nsid: toolsNSID, record: record, valid: true})
	}
	reject := func(name string, record map[string]any) {
		cases = append(cases, recordCase{name: toolsNSID + " rejects " + name, nsid: toolsNSID, record: record, valid: false})
	}
	withTools := func(tools ...any) map[string]any {
		return with(set, "tools", tools)
	}

	// The schema sets no limit on the number of tools, and does not compare them.
	accept("a set of one tool", withTools(tool))
	accept("a set of 200 tools", withTools(slices.Repeat([]any{tool}, 200)...))
	accept("a set without tools in it", withTools([]any{}...))
	accept("a set with two tools of the same name", withTools(tool, tool))
	reject("tools as one tool, not in a list", with(set, "tools", tool))
	reject("a tool as its name alone", withTools("get_frost_dates"))
	reject("a tool that is null", withTools(nil))

	reject("a tool without name", withTools(without(tool, "name")))
	reject("a tool without schema", withTools(without(tool, "schema")))
	accept("a tool without description", withTools(without(tool, "description")))
	for _, field := range []string{"name", "description", "schema"} {
		reject("a tool with "+field+" as a number", withTools(with(tool, field, 42)))
		reject("a tool with "+field+" null", withTools(with(tool, field, nil)))
	}
	accept("a tool with an empty name", withTools(with(tool, "name", "")))
	accept("a tool with an empty description", withTools(with(tool, "description", "")))
	accept("a tool with an empty text as its schema", withTools(with(tool, "schema", textForm(""))))
	reject("a set whose last tool alone is without schema", withTools(tool, tool, without(tool, "schema")))

	for _, f := range []struct {
		field    string
		maxBytes int
	}{
		{"name", 256},
		{"description", 20480},
	} {
		accept(fmt.Sprintf("a tool with a %v of %v bytes", f.field, f.maxBytes), withTools(with(tool, f.field, strings.Repeat("x", f.maxBytes))))
		reject(fmt.Sprintf("a tool with a %v of %v bytes", f.field, f.maxBytes+1), withTools(with(tool, f.field, strings.Repeat("x", f.maxBytes+1))))
	}

	// The two forms. What the text or the blob says is not checked, so a schema that is no JSON Schema is accepted.
	withSchema := func(schema any) map[string]any {
		return withTools(with(tool, "schema", schema))
	}
	accept("a schema as text", withSchema(textForm(`{"type":"object","properties":{}}`)))
	accept("a schema as a blob", withSchema(blobForm("application/json")))
	accept("a schema as a blob of another MIME type", withSchema(blobForm("application/schema+json")))
	accept("a schema as text that is not JSON", withSchema(textForm("one location, please")))
	accept("a schema as text of 20,480 bytes", withSchema(textForm(strings.Repeat("x", 20480))))
	reject("a schema as text of 20,481 bytes", withSchema(textForm(strings.Repeat("x", 20481))))
	reject("a schema as text without text", withSchema(without(textForm(""), "text")))
	reject("a schema as text with text as a JSON object", withSchema(textForm(map[string]any{"type": "object"})))
	reject("a schema as a blob without blob", withSchema(without(blobForm("application/json"), "blob")))
	schema := blobForm("application/json")
	reject("a schema as a blob with an empty MIME type inside it", withSchema(with(schema, "blob", with(schema["blob"].(map[string]any), "mimeType", ""))))
	for _, c := range slices.Concat(mimeTypeCases(), nameCases()) {
		cases = append(cases, recordCase{name: fmt.Sprintf("%v a schema as a blob %v", toolsNSID, c.name), nsid: toolsNSID, record: withSchema(c.form), valid: c.valid})
	}
	reject("a schema without $type", withSchema(without(textForm(`{"type":"object"}`), "$type")))
	reject("a schema as a string", withSchema(`{"type":"object"}`))
	reject("a schema as the JSON Schema itself", withSchema(map[string]any{"type": "object", "properties": map[string]any{}}))
	accept("a schema of a form the schema does not know", withSchema(map[string]any{"$type": defsNSID + "#grammar"}))

	return cases
}

// textForm of content: text held in the record.
func textForm(s any) map[string]any {
	return map[string]any{"$type": defsNSID + "#text", "text": s}
}

// blobForm of content: a blob beside the record, of the given MIME type, both inside the blob and beside it.
func blobForm(mimeType string) map[string]any {
	return map[string]any{"$type": defsNSID + "#blob", "blob": map[string]any{
		"$type":    "blob",
		"ref":      map[string]any{"$link": "bafkreicwyfdj2up3jeci2bjqc7fgvd24v2wruutsdlhsfoehlnbj5pplni"},
		"mimeType": mimeType,
		"size":     3172,
	}, "mimeType": mimeType}
}

// blobCase is a blob form of content that must be accepted or rejected for what the record says of the blob beside it.
type blobCase struct {
	name  string
	form  map[string]any
	valid bool
}

// mimeTypeCases with a blob that is an image by its own type. The schema does not check that the record's type has the
// form of one.
func mimeTypeCases() []blobCase {
	form := blobForm("image/bmp")
	return []blobCase{
		{"with its own MIME type beside it", form, true},
		{"with another MIME type beside it", with(form, "mimeType", "text/plain"), true},
		{"with a MIME type with a parameter beside it", with(form, "mimeType", "text/plain; charset=utf-8"), true},
		{"with a MIME type of 1 byte beside it", with(form, "mimeType", "x"), true},
		{"without a MIME type beside it", without(form, "mimeType"), false},
		{"with an empty MIME type beside it", with(form, "mimeType", ""), false},
		{"with text beside it that is no MIME type", with(form, "mimeType", "a poem"), true},
		{"with a MIME type of 255 bytes beside it", with(form, "mimeType", "text/"+strings.Repeat("x", 250)), true},
		{"with a MIME type of 256 bytes beside it", with(form, "mimeType", "text/"+strings.Repeat("x", 251)), false},
		{"with a number as the MIME type beside it", with(form, "mimeType", 42), false},
		{"with null as the MIME type beside it", with(form, "mimeType", nil), false},
		{"with a list as the MIME type beside it", with(form, "mimeType", []any{"text/plain"}), false},
	}
}

// nameCases with the name of the file that the blob came from. The schema does not check that the name has no path, which
// [lexicons.CheckRules] does.
func nameCases() []blobCase {
	form := blobForm("image/png")
	return []blobCase{
		{"without a name", form, true},
		{"with a name", with(form, "name", "harbour.png"), true},
		{"with a name with spaces and letters outside ASCII", with(form, "name", "Min bl\u00e5 b\u00e5d \u2693 (2).png"), true},
		{"with a name of 1 byte", with(form, "name", "x"), true},
		{"with an empty name", with(form, "name", ""), false},
		{"with a name of 255 bytes", with(form, "name", strings.Repeat("x", 255)), true},
		{"with a name of 256 bytes", with(form, "name", strings.Repeat("x", 256)), false},
		{"with a name of 86 characters and 258 bytes", with(form, "name", strings.Repeat("\u6e2f", 86)), false},
		{"with a name that has a path", with(form, "name", "photos/harbour.png"), true},
		{"with a number as the name", with(form, "name", 42), false},
		{"with null as the name", with(form, "name", nil), false},
	}
}

// text of exactly the given number of bytes and graphemes: graphemes-1 times "a", then an "e" carrying combining marks
// for the remaining bytes.
func text(t *testing.T, bytes, graphemeCount int) string {
	t.Helper()

	s := strings.Repeat("a", graphemeCount-1) + "e"
	rest := bytes - len(s)
	if rest == 1 || rest < 0 {
		t.Fatalf("cannot make text of %v bytes and %v graphemes", bytes, graphemeCount)
	}
	if rest%2 == 1 {
		s += "\u20dd" // COMBINING ENCLOSING CIRCLE, 3 bytes
		rest -= 3
	}
	s += strings.Repeat("\u0301", rest/2) // COMBINING ACUTE ACCENT, 2 bytes

	is.Equal(t, bytes, len(s))
	is.Equal(t, graphemeCount, countGraphemes(s))
	is.Equal(t, graphemeCount, uniseg.GraphemeClusterCount(s))
	return s
}

// personText that a person could give as a name or title, near and past the given limits. Each value is either
// light, of one to four bytes per piece, or mixed, with heavier pieces (decomposed letters, conjuncts, emoji with
// modifiers, emoji joined into one grapheme) and runs of combining marks, so that it can be over either limit alone.
func personText(maxGraphemes, maxBytes int) hegel.Generator[string] {
	lightClusters := []string{
		"a", "Z", " ", "-", "é", "e\u0301", "ø", "ß", "日", "本", "語", "한", "ㄱ", "क", "🙂", "🇩", "\u0301", "\u200d", "\ufe0f",
	}
	heavyClusters := []string{
		"\u1100\u1161\u11a8", "ᄀᄀᄀ각", "क्षि", "स्त्री", "ஸ்ரீ", "กั้", "สวัสดี", "مَّ", "שָׁ", "ཀྵ",
		"👍🏽", "❤️", "1️⃣", "🇩🇰", "🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f",
		"👨\u200d👩\u200d👧\u200d👦", "👩🏻\u200d❤️\u200d💋\u200d👨🏼", "🧑🏿\u200d🚀",
	}
	allClusters := slices.Concat(lightClusters, heavyClusters)

	light := hegel.OneOf(
		hegel.SampledFrom(lightClusters),
		hegel.Text().MinSize(1).MaxSize(1),
	)
	mixed := hegel.OneOf(
		hegel.SampledFrom(lightClusters),
		hegel.SampledFrom(heavyClusters),
		hegel.Text().MinSize(1).MaxSize(4),
		hegel.Composite(func(tc hegel.TestCase) string {
			base := hegel.Draw(tc, hegel.SampledFrom(allClusters))
			marks := hegel.Draw(tc, hegel.Integers(0, 80))
			return base + strings.Repeat("\u0301", marks)
		}),
	)

	return hegel.Composite(func(tc hegel.TestCase) string {
		piece := light
		if hegel.Draw(tc, hegel.Booleans()) {
			piece = mixed
		}
		count := hegel.Draw(tc, hegel.OneOf(
			hegel.Integers(0, 2*maxGraphemes),
			hegel.Integers(maxGraphemes-2, maxGraphemes+2),
		))
		var b strings.Builder
		for range count {
			b.WriteString(hegel.Draw(tc, piece))
		}
		s := b.String()

		// Sometimes grow the last grapheme with combining marks to land on or right by the byte limit.
		if hegel.Draw(tc, hegel.Booleans()) {
			target := hegel.Draw(tc, hegel.Integers(maxBytes-2, maxBytes+2))
			if s == "" {
				s = "e"
			}
			rest := target - len(s)
			if rest >= 2 {
				if rest%2 == 1 {
					s += "\u20dd"
					rest -= 3
				}
				s += strings.Repeat("\u0301", rest/2)
			}
		}
		return s
	})
}

// anyText of any characters, near and past the given byte limit.
func anyText(maxBytes int) hegel.Generator[string] {
	return hegel.Composite(func(tc hegel.TestCase) string {
		s := hegel.Draw(tc, hegel.Text().MaxSize(maxBytes+4))
		// Sometimes pad with "x" to land on or right by the limit.
		if hegel.Draw(tc, hegel.Booleans()) {
			target := hegel.Draw(tc, hegel.Integers(maxBytes-2, maxBytes+2))
			if len(s) < target {
				s += strings.Repeat("x", target-len(s))
			}
		}
		return s
	})
}

// offeredTool is a tool in a set, and what is wrong with it, which is empty for a valid tool.
type offeredTool struct {
	tool  map[string]any
	fault string
}

// offeredTools with a schema of either form, with and without a description, of which about one in twenty has a fault.
func offeredTools() hegel.Generator[offeredTool] {
	faults := []struct {
		name  string
		plant func(tool map[string]any) map[string]any
	}{
		{"no name", func(tool map[string]any) map[string]any { return without(tool, "name") }},
		{"no schema", func(tool map[string]any) map[string]any { return without(tool, "schema") }},
		{"a name that is too long", func(tool map[string]any) map[string]any { return with(tool, "name", strings.Repeat("x", 257)) }},
		{"a description that is too long", func(tool map[string]any) map[string]any {
			return with(tool, "description", strings.Repeat("x", 20481))
		}},
		{"a schema whose text is too long", func(tool map[string]any) map[string]any {
			return with(tool, "schema", textForm(strings.Repeat("x", 20481)))
		}},
		{"a schema whose MIME type is too long", func(tool map[string]any) map[string]any {
			return with(tool, "schema", with(blobForm("application/json"), "mimeType", strings.Repeat("x", 256)))
		}},
		{"a schema whose blob has no MIME type beside it", func(tool map[string]any) map[string]any {
			return with(tool, "schema", without(blobForm("application/json"), "mimeType"))
		}},
		{"a schema whose blob has an empty MIME type beside it", func(tool map[string]any) map[string]any {
			return with(tool, "schema", with(blobForm("application/json"), "mimeType", ""))
		}},
		{"a schema whose blob has a name that is too long", func(tool map[string]any) map[string]any {
			return with(tool, "schema", with(blobForm("application/json"), "name", strings.Repeat("x", 256)))
		}},
		{"a schema whose blob has an empty name", func(tool map[string]any) map[string]any {
			return with(tool, "schema", with(blobForm("application/json"), "name", ""))
		}},
		{"a schema without its form", func(tool map[string]any) map[string]any {
			return with(tool, "schema", map[string]any{"type": "object"})
		}},
	}

	// A character is at most 4 bytes, so text of a quarter of a limit is always within it.
	return hegel.Composite(func(tc hegel.TestCase) offeredTool {
		tool := map[string]any{
			"name":   hegel.Draw(tc, hegel.Text().MaxSize(256/4)),
			"schema": textForm(hegel.Draw(tc, hegel.Text().MaxSize(20480/4))),
		}
		if hegel.Draw(tc, hegel.Booleans()) {
			tool["schema"] = blobForm("application/json")
			if hegel.Draw(tc, hegel.Booleans()) {
				tool["schema"] = with(blobForm("text/plain"), "mimeType", hegel.Draw(tc, hegel.Text().MinSize(1).MaxSize(255/4)))
			}
			if hegel.Draw(tc, hegel.Booleans()) {
				tool["schema"] = with(tool["schema"].(map[string]any), "name", hegel.Draw(tc, hegel.Text().MinSize(1).MaxSize(255/4)))
			}
		}
		if hegel.Draw(tc, hegel.Booleans()) {
			tool["description"] = hegel.Draw(tc, hegel.Text().MaxSize(20480/4))
		}
		if hegel.Draw(tc, hegel.Integers(0, 19)) < 19 {
			return offeredTool{tool: tool}
		}
		fault := faults[hegel.Draw(tc, hegel.Integers(0, len(faults)-1))]
		return offeredTool{tool: fault.plant(tool), fault: fault.name}
	})
}

// checkNameLimits that text in a field with a grapheme and a byte limit is accepted exactly when it is within both.
// Graphemes are counted by Unicode 17.0 with clipperhouse/uax29, apart from the validator. The Lexicon does not say
// which version of Unicode to count by, so where a count by Unicode 15.0 (with rivo/uniseg) disagrees about the
// grapheme limit, either verdict is defensible, and the case is skipped; see the test of Devanagari conjuncts. The
// skip is not narrowed to a list of the characters involved, because that list grows with Unicode: the Indic
// viramas that Unicode 15.1 joins into conjuncts are among them, and so is the Myanmar virama, by Unicode 17.0.
func checkNameLimits(ht *hegel.T, v *lexicons.Validator, nsid string, base map[string]any, field, s string, maxGraphemes, maxBytes int) {
	bytes, count := len(s), countGraphemes(s)
	withinBytes := bytes <= maxBytes
	withinGraphemes := count <= maxGraphemes
	if withinBytes && withinGraphemes != (uniseg.GraphemeClusterCount(s) <= maxGraphemes) {
		ht.Event("skipped: Unicode versions disagree about the grapheme limit")
		ht.Assume(false)
	}

	switch {
	case withinBytes && withinGraphemes:
		ht.Event("within both limits")
	case withinGraphemes:
		ht.Event("over the byte limit only")
	case withinBytes:
		ht.Event("over the grapheme limit only")
	default:
		ht.Event("over both limits")
	}

	within := withinBytes && withinGraphemes
	err := validate(ht, v, nsid, with(base, field, s))
	if within && err != nil {
		ht.Fatalf("%q (%v graphemes, %v bytes) was rejected: %v", s, count, bytes, err)
	}
	if !within && err == nil {
		ht.Fatalf("%q (%v graphemes, %v bytes) was accepted", s, count, bytes)
	}
}

// countGraphemes in s by Unicode's extended grapheme clusters.
func countGraphemes(s string) int {
	var n int
	for it := graphemes.FromString(s); it.Next(); {
		n++
	}
	return n
}

// showPaths of the fields and union choices in a definition, and of its optional fields left out, each as true in shown
// if the value shows it, and as false if neither this value nor an earlier one does. The id is of the Lexicon the
// definition is in. A nil value shows none of them. A definition that refers to itself is not supported.
func showPaths(t *testing.T, catalog lexicon.Catalog, id, path string, def, value any, shown map[string]bool) {
	t.Helper()

	follow := func(ref, path string, value any) {
		full := fullRef(id, ref)
		refID, _, _ := strings.Cut(full, "#")
		showPaths(t, catalog, refID, path, resolve(t, catalog, full), value, shown)
	}
	switch d := def.(type) {
	case lexicon.SchemaObject:
		object, _ := value.(map[string]any)
		for name, property := range d.Properties {
			field, ok := object[name]
			p := strings.TrimPrefix(path+"."+name, ".")
			shown[p] = shown[p] || ok
			if !slices.Contains(d.Required, name) {
				leftOut := p + " left out"
				shown[leftOut] = shown[leftOut] || object != nil && !ok
			}
			showPaths(t, catalog, id, p, property.Inner, field, shown)
		}
	case lexicon.SchemaArray:
		items, _ := value.([]any)
		for _, item := range append([]any{nil}, items...) {
			showPaths(t, catalog, id, path+"[]", d.Items.Inner, item, shown)
		}
	case lexicon.SchemaRef:
		follow(d.Ref, path, value)
	case lexicon.SchemaUnion:
		object, _ := value.(map[string]any)
		for _, ref := range d.Refs {
			p := path + " as " + fullRef(id, ref)
			var choice any
			if object["$type"] == fullRef(id, ref) {
				choice = value
			}
			shown[p] = shown[p] || choice != nil
			follow(ref, p, choice)
		}
	}
}

type lexiconFile struct {
	// path of the file, starting with the directory it was read from.
	path string
	// rel path of the file, from the parent of the directory it was read from.
	rel      string
	bytes    []byte
	id       string
	mainType string
	raw      map[string]any
	schema   lexicon.SchemaFile
}

// readLexiconFiles under dir, with paths that start with dir, and paths relative to its parent.
func readLexiconFiles(t *testing.T, dir string) []lexiconFile {
	t.Helper()

	var files []lexiconFile
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.Dir(dir), path)
		if err != nil {
			return err
		}
		f := lexiconFile{path: path, rel: rel, bytes: b}
		if err := json.Unmarshal(b, &f.raw); err != nil {
			return fmt.Errorf("%v: %w", path, err)
		}
		if err := json.Unmarshal(b, &f.schema); err != nil {
			return fmt.Errorf("%v: %w", path, err)
		}
		f.id, _ = f.raw["id"].(string)
		defs, _ := f.raw["defs"].(map[string]any)
		if main, ok := defs["main"].(map[string]any); ok {
			f.mainType, _ = main["type"].(string)
		}
		files = append(files, f)
		return nil
	})
	is.NotError(t, err)
	return files
}

// refs in a Lexicon, from its ref and union definitions, in the full form that a catalog resolves.
func refs(id string, node any) []string {
	var found []string
	switch n := node.(type) {
	case map[string]any:
		switch n["type"] {
		case "ref":
			found = append(found, fullRef(id, n["ref"]))
		case "union":
			list, _ := n["refs"].([]any)
			for _, ref := range list {
				found = append(found, fullRef(id, ref))
			}
		}
		for _, child := range n {
			found = append(found, refs(id, child)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, refs(id, child)...)
		}
	}
	return found
}

func fullRef(id string, ref any) string {
	s := fmt.Sprint(ref)
	if strings.HasPrefix(s, "#") {
		return id + s
	}
	return s
}

type fault struct {
	description string
	lexicon     []byte
}

// plantFaults in a Lexicon, each loosening one constraint, and return the changed Lexicons.
func plantFaults(t *testing.T, raw map[string]any) []fault {
	t.Helper()

	var faults []fault
	emit := func(description string) {
		b, err := json.Marshal(raw)
		is.NotError(t, err)
		faults = append(faults, fault{description: description, lexicon: b})
	}

	// walkNames walks a map from names to definitions, such as defs and properties, whose keys are never constraints.
	var walkSchema func(path string, node any)
	walkNames := func(path string, node any) {
		names, _ := node.(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(names)) {
			walkSchema(path+"."+name, names[name])
		}
	}
	walkSchema = func(path string, node any) {
		switch n := node.(type) {
		case map[string]any:
			if required, ok := n["required"].([]any); ok {
				for i, field := range required {
					n["required"] = slices.Delete(slices.Clone(required), i, i+1)
					emit(fmt.Sprintf("%v: drop %v from required", path, field))
				}
				n["required"] = required
			}
			for _, key := range slices.Sorted(maps.Keys(n)) {
				value, isNumber := n[key].(float64)
				switch {
				case isNumber && strings.HasPrefix(key, "max"):
					n[key] = value + 1
					emit(fmt.Sprintf("%v: raise %v from %v to %v", path, key, value, value+1))
					n[key] = value
				case isNumber && strings.HasPrefix(key, "min") && (key == "minimum" || value > 0):
					n[key] = value - 1
					emit(fmt.Sprintf("%v: lower %v from %v to %v", path, key, value, value-1))
					n[key] = value
				case key == "format" || key == "enum" || key == "const" || key == "accept":
					saved := n[key]
					delete(n, key)
					emit(fmt.Sprintf("%v: drop %v", path, key))
					n[key] = saved
				}
			}
			for _, key := range slices.Sorted(maps.Keys(n)) {
				if key == "properties" {
					walkNames(path+"."+key, n[key])
				} else {
					walkSchema(path+"."+key, n[key])
				}
			}
		case []any:
			for i, child := range n {
				walkSchema(fmt.Sprintf("%v[%v]", path, i), child)
			}
		}
	}
	walkNames("defs", raw["defs"])
	return faults
}

// recordCID of a record given as JSON: the content hash of its DAG-CBOR encoding, as a repository computes it.
func recordCID(t *testing.T, record []byte) string {
	t.Helper()
	data, err := atdata.UnmarshalJSON(record)
	is.NotError(t, err)
	b, err := atdata.MarshalCBOR(data)
	is.NotError(t, err)
	c, err := cid.NewPrefixV1(cid.DagCBOR, multihash.SHA2_256).Sum(b)
	is.NotError(t, err)
	return c.String()
}

func newValidator(t *testing.T) *lexicons.Validator {
	t.Helper()
	v, err := lexicons.NewValidator()
	is.NotError(t, err)
	return v
}

// newCatalog of the Lexicons in dir, and the atproto Lexicons they refer to.
func newCatalog(t *testing.T, dir string) *lexicon.BaseCatalog {
	t.Helper()
	catalog := lexicon.NewBaseCatalog()
	is.NotError(t, catalog.LoadDirectory(dir))
	is.NotError(t, atprotolex.AddTo(catalog))
	return catalog
}

// resolve the definition that the reference names: an NSID for the main one, or an NSID with a fragment for another.
func resolve(t *testing.T, catalog lexicon.Catalog, ref string) any {
	t.Helper()
	schema, err := catalog.Resolve(ref)
	is.NotError(t, err)
	return schema.Def
}

// validate a record given as a map, as the JSON it marshals to.
func validate(t testing.TB, v *lexicons.Validator, nsid string, record map[string]any) error {
	t.Helper()
	b, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	return v.Validate(nsid, b)
}

func readExample(t *testing.T, nsid, name string) map[string]any {
	t.Helper()
	return readJSON(t, filepath.Join(examplesDir, nsid, name))
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	var m map[string]any
	is.NotError(t, json.Unmarshal(readFile(t, path), &m), path)
	return m
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	is.NotError(t, err)
	return b
}

// with a field set to the value, in a copy of the record.
func with(record map[string]any, field string, value any) map[string]any {
	r := maps.Clone(record)
	r[field] = value
	return r
}

// without the fields, in a copy of the record.
func without(record map[string]any, fields ...string) map[string]any {
	r := maps.Clone(record)
	for _, field := range fields {
		delete(r, field)
	}
	return r
}

func TestValidator_ValidateKey(t *testing.T) {
	v := newValidator(t)

	tests := []struct {
		name, nsid, key string
		valid           bool
	}{
		{"accepts self for an assistant", assistantNSID, "self", true},
		{"accepts self for a persona", personaNSID, "self", true},
		{"rejects a TID for an assistant", assistantNSID, "3n56a424bc22b", false},
		{"rejects self in another case for a persona", personaNSID, "Self", false},
		{"accepts a TID for a part", partNSID, "3n56a424bc22b", true},
		{"accepts a TID for a model", modelNSID, "3n56a424bc22b", true},
		{"accepts a TID for a tool set", toolsNSID, "3n56a424bc22b", true},
		{"accepts a TID for a conversation", "org.samsin.alpha.conversation.meta", "3n56a424bc22b", true},
		{"rejects self for a part", partNSID, "self", false},
		{"rejects a TID that is too short for a part", partNSID, "3n56a424bc22", false},
		{"rejects an empty key", partNSID, "", false},
		{"rejects a key for a Lexicon that is not a record", "org.samsin.alpha.space.assistant", "3n56a424bc22b", false},
		{"rejects a key for a Lexicon that does not exist", "org.samsin.alpha.teapot", "self", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := v.ValidateKey(test.nsid, test.key)
			is.Equal(t, test.valid, err == nil, fmt.Sprint(err))
		})
	}
}
