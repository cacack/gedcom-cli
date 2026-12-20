package cli

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The key glossary in CONTRIBUTING.md gives each JSON key one meaning and one
// type. TestJSONGlossary holds every report to it, through the golden files
// and the json tags of the report structs.

// glossaryFile is the file the glossary is in, and glossaryHeading its
// section.
const (
	glossaryFile    = "../../CONTRIBUTING.md"
	glossaryHeading = "## JSON keys"
)

// glossaryExceptions are keys that have more than one type for now, each
// with the issue that gives it one. Their glossary rows describe every type
// they have; the test checks that they are there, and fails once one has a
// single type that fits its row. It is empty: every key has one type.
var glossaryExceptions = map[string]string{}

// glossaryEntry is one key's row: its type, and the line it is on.
type glossaryEntry struct {
	typ  string
	line int
}

// readGlossary reads the glossary table: the keys in backticks in each row's
// first cell, each with the row's second cell as its type.
func readGlossary(t *testing.T) map[string]glossaryEntry {
	t.Helper()
	b, err := os.ReadFile(glossaryFile)
	if err != nil {
		t.Fatal(err)
	}
	key := regexp.MustCompile("`([^`]+)`")
	glossary := map[string]glossaryEntry{}
	in := false
	for i, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			in = line == glossaryHeading
			continue
		case !in || !strings.HasPrefix(line, "| `"):
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			t.Fatalf("%s:%d: want | key | type | meaning |", glossaryFile, i+1)
		}
		for _, m := range key.FindAllStringSubmatch(cells[1], -1) {
			if _, ok := glossary[m[1]]; ok {
				t.Errorf("%s:%d: key %q is in the glossary twice", glossaryFile, i+1, m[1])
			}
			glossary[m[1]] = glossaryEntry{typ: strings.TrimSpace(cells[2]), line: i + 1}
		}
	}
	if len(glossary) == 0 {
		t.Fatalf("%s has no glossary under %q", glossaryFile, glossaryHeading)
	}
	return glossary
}

// jsonType is v's type as the glossary writes it: string, number, boolean,
// null, object, or "array of" its elements' type; an empty array is "array".
// A key whose glossary type is "map of T" holds an object whose keys are
// data: its type is "map of" its values' type, and its keys are not keys of
// the glossary.
func jsonType(v any, glossaryType string) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array" + elementType(v)
	case map[string]any:
		if strings.HasPrefix(glossaryType, "map of ") {
			return "map" + elementType(slices.Collect(maps.Values(v)))
		}
		return "object"
	}
	return "unknown"
}

// elementType is " of" the type of values, or "" for none. Values of several
// types are joined by " | ", which no glossary type has.
func elementType(values []any) string {
	var types []string
	for _, v := range values {
		types = append(types, jsonType(v, ""))
	}
	slices.Sort(types)
	types = slices.Compact(types)
	// An empty array among arrays of a type is an array of that type.
	if len(types) > 1 && types[0] == "array" && strings.HasPrefix(types[1], "array of ") {
		types = types[1:]
	}
	if len(types) == 0 {
		return ""
	}
	return " of " + strings.Join(types, " | ")
}

// fitsGlossary reports whether a value of type got fits the glossary type
// want: exactly, or as null where want ends "or null", or as an empty array
// or map where want is one.
func fitsGlossary(got, want string) bool {
	base, nullable := strings.CutSuffix(want, " or null")
	switch {
	case got == "null":
		return nullable
	case got == "array":
		return strings.HasPrefix(base, "array of ")
	case got == "map":
		return strings.HasPrefix(base, "map of ")
	}
	return got == base
}

// keyUse is one value of a key in a golden file.
type keyUse struct {
	file, typ string
}

// goldenKeys walks every golden JSON file and returns each key's uses.
func goldenKeys(t *testing.T, glossary map[string]glossaryEntry) map[string][]keyUse {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(goldenDir, "json", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	uses := map[string][]keyUse{}
	var walk func(file string, v any)
	walk = func(file string, v any) {
		switch v := v.(type) {
		case []any:
			for _, e := range v {
				walk(file, e)
			}
		case map[string]any:
			for key, value := range v {
				g := glossary[key].typ
				uses[key] = append(uses[key], keyUse{filepath.Base(file), jsonType(value, g)})
				if strings.HasPrefix(g, "map of ") {
					continue // its keys are data
				}
				walk(file, value)
			}
		}
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var report any
		if err := json.Unmarshal(b, &report); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		walk(file, report)
	}
	return uses
}

// TestJSONGlossary fails for a key of a golden file or a report struct that
// the glossary does not have, and for a key with two types across the golden
// files or a type other than the glossary's. glossaryExceptions are checked
// for their row, and fail once they have one type that fits it.
func TestJSONGlossary(t *testing.T) {
	glossary := readGlossary(t)
	for key, issue := range glossaryExceptions {
		if _, ok := glossary[key]; !ok {
			t.Errorf("exception %q (%s) is not in the glossary", key, issue)
		}
	}

	uses := goldenKeys(t, glossary)
	for _, key := range slices.Sorted(maps.Keys(uses)) {
		entry, ok := glossary[key]
		if !ok {
			t.Errorf("key %q (%s) is not in the glossary in %s", key, uses[key][0].file, glossaryFile)
			continue
		}
		// Each type the key has, with the first file it is in.
		var types, misfits []string
		for _, use := range uses[key] {
			if use.typ == "null" || use.typ == "array" || use.typ == "map" || slices.ContainsFunc(types, func(s string) bool { return strings.HasPrefix(s, use.typ+" (") }) {
				continue
			}
			types = append(types, use.typ+" ("+use.file+")")
			if !fitsGlossary(use.typ, entry.typ) {
				misfits = append(misfits, use.typ+" ("+use.file+")")
			}
		}
		if issue, ok := glossaryExceptions[key]; ok {
			if len(types) < 2 && len(misfits) == 0 {
				t.Errorf("exception %q (%s) now has one type that fits the glossary: remove it from glossaryExceptions", key, issue)
			}
			continue
		}
		if len(types) > 1 {
			t.Errorf("key %q has %d types across the golden files: %s", key, len(types), strings.Join(types, ", "))
		}
		if len(misfits) > 0 {
			t.Errorf("key %q is %s; the glossary (%s:%d) says %s", key, strings.Join(misfits, ", "), glossaryFile, entry.line, entry.typ)
		}
	}

	// A key no golden file shows, such as one a flag adds, is still a key.
	tag := regexp.MustCompile(`json:` + `"([^",]*)`) // split so this line has no tag
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			for _, m := range tag.FindAllStringSubmatch(line, -1) {
				if key := m[1]; key != "" && key != "-" {
					if _, ok := glossary[key]; !ok {
						t.Errorf("%s:%d: json key %q is not in the glossary in %s", file, i+1, key, glossaryFile)
					}
				}
			}
		}
	}
}
