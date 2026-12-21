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

	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
	"hegel.dev/go/hegel"
	"maragu.dev/is"

	"maragu.dev/samsin/lexicons"
)

const (
	assistantNSID        = "org.samsin.alpha.assistant"
	modelNSID            = "org.samsin.alpha.model"
	conversationMetaNSID = "org.samsin.alpha.conversation.meta"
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

	// The identifier fields on the model have a byte limit only, and a value is accepted exactly when it is within it,
	// whatever the characters.
	for _, f := range []struct {
		field    string
		maxBytes int
	}{
		{"name", 256},
		{"provider", 128},
	} {
		t.Run(fmt.Sprintf("accepts %v %v exactly when within %v bytes", modelNSID, f.field, f.maxBytes), func(t *testing.T) {
			base := readExample(t, modelNSID, "local-model.json")
			hegel.Test(t, func(ht *hegel.T) {
				s := hegel.Draw(ht, anyText(f.maxBytes))
				err := validate(ht, v, modelNSID, with(base, f.field, s))
				within := len(s) <= f.maxBytes
				ht.Event(fmt.Sprintf("within the limit: %v", within))
				if within && err != nil {
					ht.Fatalf("%q (%v bytes) was rejected: %v", s, len(s), err)
				}
				if !within && err == nil {
					ht.Fatalf("%q (%v bytes) was accepted", s, len(s))
				}
			}, hegel.WithTestCases(2000))
		})
	}
}

func TestNewValidator(t *testing.T) {
	t.Run("loads the embedded Lexicons, from a directory without Lexicon files", func(t *testing.T) {
		record := readExample(t, assistantNSID, "assistant.json")
		t.Chdir(t.TempDir())

		v := newValidator(t)
		is.NotError(t, validate(t, v, assistantNSID, record))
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

	// The Lexicons have no references yet, so this shows that the check above would catch a broken one.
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

	// notYetWritten are collections that a Space type lists before their record Lexicon exists.
	notYetWritten := []string{"org.samsin.alpha.conversation.part"}

	t.Run("every collection in a Space type is a record Lexicon", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		for _, f := range files {
			if f.mainType != "space" {
				continue
			}
			space, ok := resolveMain(t, catalog, f.id).(lexicon.SchemaSpace)
			is.True(t, ok, f.id)
			for _, c := range space.Collections {
				if slices.Contains(notYetWritten, c) {
					_, err := catalog.Resolve(c)
					is.True(t, err != nil, c+" exists now, so take it out of notYetWritten")
					continue
				}
				_, ok := resolveMain(t, catalog, c).(lexicon.SchemaRecord)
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
				collections = append(collections, resolveMain(t, catalog, f.id).(lexicon.SchemaSpace).Collections...)
			}
		}
		for _, f := range files {
			if f.mainType == "record" {
				is.True(t, slices.Contains(collections, f.id), f.id+" is in no Space type")
			}
		}
	})

	t.Run("every record Lexicon has an example with only the required fields, and one with every field", func(t *testing.T) {
		catalog := newCatalog(t, "org")
		for _, f := range files {
			if f.mainType != "record" {
				continue
			}
			record := resolveMain(t, catalog, f.id).(lexicon.SchemaRecord).Record
			required := append([]string{"$type"}, record.Required...)
			every := append([]string{"$type"}, slices.Collect(maps.Keys(record.Properties))...)
			slices.Sort(required)
			slices.Sort(every)

			paths, err := filepath.Glob(filepath.Join(examplesDir, f.id, "*.json"))
			is.NotError(t, err)
			var hasMinimal, hasFull bool
			for _, path := range paths {
				b, err := os.ReadFile(path)
				is.NotError(t, err)
				var example map[string]any
				is.NotError(t, json.Unmarshal(b, &example), path)
				fields := slices.Sorted(maps.Keys(example))
				hasMinimal = hasMinimal || slices.Equal(fields, required)
				hasFull = hasFull || slices.Equal(fields, every)
			}
			is.True(t, hasMinimal, fmt.Sprintf("add an example under %v with only the fields %v", filepath.Join(examplesDir, f.id), required))
			is.True(t, hasFull, fmt.Sprintf("add an example under %v with every field %v", filepath.Join(examplesDir, f.id), every))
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
			_, ok := resolveMain(t, catalog, d.Name()).(lexicon.SchemaRecord)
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
	// a minimum by one, or drops a format, enum, or const. At least one record case that must be rejected is then
	// accepted, and every case that must be accepted still is. Constraints of other kinds are not planted; add them to
	// [plantFaults] when a Lexicon uses them.
	t.Run("every planted fault makes a record case fail", func(t *testing.T) {
		cases := recordCases(t)
		for _, f := range files {
			for _, fault := range plantFaults(t, f.raw) {
				t.Run(f.id+": "+fault.description, func(t *testing.T) {
					dir := t.TempDir()
					for _, g := range files {
						b := g.bytes
						if g.path == f.path {
							b = fault.lexicon
						}
						path := filepath.Join(dir, g.path)
						is.NotError(t, os.MkdirAll(filepath.Dir(path), 0o755))
						is.NotError(t, os.WriteFile(path, b, 0o644))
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
	model := readExample(t, modelNSID, "local-model.json")
	conversationMeta := readExample(t, conversationMetaNSID, "titled.json")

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
		{modelNSID, model, []string{"name", "provider", "createdAt"}, []string{"name", "displayName", "provider", "createdAt"}},
		{conversationMetaNSID, conversationMeta, []string{"createdAt"}, []string{"title", "createdAt"}},
	} {
		for _, field := range r.required {
			reject(r.nsid, "a record without "+field, without(r.record, field))
		}

		for _, field := range r.fields {
			reject(r.nsid, field+" as a number", with(r.record, field, 42))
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

	return cases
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

type lexiconFile struct {
	path     string
	bytes    []byte
	id       string
	mainType string
	raw      map[string]any
	schema   lexicon.SchemaFile
}

// readLexiconFiles under dir, with paths that start with dir.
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
		f := lexiconFile{path: path, bytes: b}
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
				case key == "format" || key == "enum" || key == "const":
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

func newValidator(t *testing.T) *lexicons.Validator {
	t.Helper()
	v, err := lexicons.NewValidator()
	is.NotError(t, err)
	return v
}

func newCatalog(t *testing.T, dir string) *lexicon.BaseCatalog {
	t.Helper()
	catalog := lexicon.NewBaseCatalog()
	is.NotError(t, catalog.LoadDirectory(dir))
	return catalog
}

// resolveMain definition of the Lexicon with the given NSID.
func resolveMain(t *testing.T, catalog lexicon.Catalog, nsid string) any {
	t.Helper()
	schema, err := catalog.Resolve(nsid)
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
	b, err := os.ReadFile(path)
	is.NotError(t, err)
	var m map[string]any
	is.NotError(t, json.Unmarshal(b, &m), path)
	return m
}

// with a field set to the value, in a copy of the record.
func with(record map[string]any, field string, value any) map[string]any {
	r := maps.Clone(record)
	r[field] = value
	return r
}

// without a field, in a copy of the record.
func without(record map[string]any, field string) map[string]any {
	r := maps.Clone(record)
	delete(r, field)
	return r
}
