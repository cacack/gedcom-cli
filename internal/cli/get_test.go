package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

const records = "testdata/records.ged"

const (
	recordI1 = `0 @I1@ INDI
1 NAME Cora /Sample/
1 SEX F
1 BIRT
2 DATE 3 MAR 1901
2 PLAC Springfield, Example County
1 DEAT
2 DATE 14 NOV 1978
1 FAMS @F1@
`
	recordF1 = `0 @F1@ FAM
1 HUSB @I2@
1 WIFE @I1@
1 CHIL @I3@
1 MARR
2 DATE 12 JUN 1923
`
)

func TestGetText(t *testing.T) {
	tests := []struct {
		name  string
		xrefs []string
		want  string
	}{
		{"one record", []string{"@I1@"}, recordI1},
		{"argument order", []string{"@F1@", "@I1@"}, recordF1 + recordI1},
		{"bare xref", []string{"I1", "@F1@"}, recordI1 + recordF1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"get", records}, tt.xrefs...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
}

// TestGetTextMatchesFixture checks that every record comes back as the lines
// it has in the file, with no header or trailer.
func TestGetTextMatchesFixture(t *testing.T) {
	data, err := os.ReadFile(records)
	if err != nil {
		t.Fatal(err)
	}
	for _, xref := range []string{"@U1@", "@I1@", "@I2@", "@I3@", "@F1@", "@S1@", "@R1@", "@O1@"} {
		start := strings.Index(string(data), "0 "+xref+" ")
		if start < 0 {
			t.Fatalf("fixture has no record %s", xref)
		}
		want := string(data)[start:]
		want = want[:1+strings.Index(want[1:], "\n0 ")+1]

		code, stdout, stderr := run(t, "get", records, xref)
		if code != ExitOK || stderr != "" {
			t.Fatalf("%s: exit = %d, stderr = %q", xref, code, stderr)
		}
		if stdout != want {
			t.Errorf("%s: stdout =\n%s\nwant\n%s", xref, stdout, want)
		}
	}
}

func TestGetJSON(t *testing.T) {
	tests := []struct {
		name  string
		xrefs []string
		want  []string // the xref of each element, in order
	}{
		{"one record is still an array", []string{"@I1@"}, []string{"@I1@"}},
		{"argument order", []string{"F1", "@I2@", "@S1@"}, []string{"@F1@", "@I2@", "@S1@"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"get", "--format", "json", records}, tt.xrefs...)
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			var got []map[string]any
			if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
				t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d elements, want %d:\n%s", len(got), len(tt.want), stdout)
			}
			for i, xref := range tt.want {
				if got[i]["xref"] != xref {
					t.Errorf("element %d xref = %v, want %s", i, got[i]["xref"], xref)
				}
			}
		})
	}
}

// TestGetJSONType checks that every record type carries its tag as type.
func TestGetJSONType(t *testing.T) {
	xrefs := []string{"@U1@", "@I1@", "@F1@", "@S1@", "@R1@", "@O1@"}
	code, stdout, stderr := run(t, append([]string{"get", "--format", "json", records}, xrefs...)...)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []struct {
		Type string `json:"type"`
		XRef string `json:"xref"`
	}
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	want := []string{"SUBM", "INDI", "FAM", "SOUR", "REPO", "OBJE"}
	if len(got) != len(want) {
		t.Fatalf("got %d elements, want %d", len(got), len(want))
	}
	for i, element := range got {
		if element.Type != want[i] || element.XRef != xrefs[i] {
			t.Errorf("element %d = %+v, want type %s, xref %s", i, element, want[i], xrefs[i])
		}
	}
}

// TestGetJSONUntypedRecord covers a record the library has no typed entity
// for: its lines are emitted as any other record's.
func TestGetJSONUntypedRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.ged")
	const data = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n0 @X1@ _CUST\n1 _VAL invented\n0 TRLR\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "get", "--format", "json", path, "@X1@")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]any
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	if len(got) != 1 || got[0]["xref"] != "@X1@" || got[0]["type"] != "_CUST" || !strings.Contains(stdout, `"value": "invented"`) {
		t.Errorf("unexpected output:\n%s", stdout)
	}
}

const recordsHeader = `0 HEAD
1 SOUR gedcom-cli-test
1 GEDC
2 VERS 5.5.1
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
1 SUBM @U1@
`

// TestGetHeaderText checks that HEAD prints the header's lines as the file
// has them, in argument order among records.
func TestGetHeaderText(t *testing.T) {
	if !strings.HasPrefix(readFile(t, records), recordsHeader) {
		t.Fatal("recordsHeader is not the fixture's header")
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"header alone", []string{"HEAD"}, recordsHeader},
		{"argument order", []string{"@I1@", "HEAD", "F1"}, recordI1 + recordsHeader + recordF1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"get", records}, tt.args...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
}

// TestGetHeaderJSON checks that the header has type HEAD, its line number and
// its lines, in argument order among records.
func TestGetHeaderJSON(t *testing.T) {
	code, stdout, stderr := run(t, "get", "--format", "json", records, "@I1@", "HEAD")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []struct {
		Type          string `json:"type"`
		XRef          string `json:"xref"`
		Line          int    `json:"line"`
		Substructures []struct {
			Tag string `json:"tag"`
		} `json:"substructures"`
	}
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	if len(got) != 2 || got[0].XRef != "@I1@" {
		t.Fatalf("unexpected output:\n%s", stdout)
	}
	header := got[1]
	if header.Type != "HEAD" || header.XRef != "" || header.Line != 1 || len(header.Substructures) != 4 {
		t.Errorf("header = %+v", header)
	}
}

// TestGetHeaderNotRedacted checks that --redact-living prints the header as
// the file has it, as the help says.
func TestGetHeaderNotRedacted(t *testing.T) {
	_, plain, _ := run(t, "get", living, "HEAD")
	code, redacted, stderr := run(t, "get", "--redact-living", living, "HEAD")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if redacted != plain || !strings.HasPrefix(readFile(t, living), plain) {
		t.Errorf("redacted header =\n%s\nwant the file's\n%s", redacted, plain)
	}
}

// TestGetHeaderXRef checks that only HEAD names the header, @HEAD@ being an
// xref, and that a missing xref beside HEAD prints nothing.
func TestGetHeaderXRef(t *testing.T) {
	for _, arg := range []string{"@HEAD@", "head"} {
		code, stdout, stderr := run(t, "get", records, arg)
		if code != ExitError || stdout != "" || !strings.Contains(stderr, "no such record: @"+strings.Trim(arg, "@")+"@\n") {
			t.Errorf("%s: exit = %d, stdout = %q, stderr = %q", arg, code, stdout, stderr)
		}
	}
	// A missing xref fails before the header is printed.
	code, stdout, stderr := run(t, "get", records, "HEAD", "@NOPE@")
	if code != ExitError || stdout != "" || !strings.Contains(stderr, "no such record: @NOPE@\n") {
		t.Errorf("HEAD @NOPE@: exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestGetMissing(t *testing.T) {
	for _, format := range []string{formatText, formatJSON} {
		t.Run(format, func(t *testing.T) {
			code, stdout, stderr := run(t, "get", "--format", format, records, "@I1@", "@NOPE@", "ZZ9")
			if code != ExitError {
				t.Errorf("exit = %d, want %d", code, ExitError)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing when a record is missing", stdout)
			}
			for _, want := range []string{"@NOPE@", "@ZZ9@"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr %q does not name %s", stderr, want)
				}
			}
			if strings.Contains(stderr, "@I1@") {
				t.Errorf("stderr %q names a record that exists", stderr)
			}
			if strings.Count(stderr, "\n") != 1 {
				t.Errorf("stderr = %q, want one message", stderr)
			}
		})
	}
}

// TestGetPartlyDelimitedXRef checks that a missing delimiter on either side is
// supplied, and that the error names the xref in its full form.
func TestGetPartlyDelimitedXRef(t *testing.T) {
	for _, xref := range []string{"I1", "@I1", "I1@", "@I1@"} {
		code, stdout, stderr := run(t, "get", records, xref)
		if code != ExitOK || stdout != recordI1 {
			t.Errorf("%s: exit = %d, stderr = %q, stdout = %q", xref, code, stderr, stdout)
		}
	}
	code, _, stderr := run(t, "get", records, "NOPE@")
	if code != ExitError || !strings.Contains(stderr, "no such record: @NOPE@\n") {
		t.Errorf("exit = %d, stderr = %q", code, stderr)
	}
}

func TestGetExitCodes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"no arguments", []string{"get"}, ExitUsage},
		{"file without xref", []string{"get", records}, ExitUsage},
		{"bad format", []string{"get", "--format", "xml", records, "@I1@"}, ExitUsage},
		{"missing file", []string{"get", "testdata/does-not-exist.ged", "@I1@"}, ExitError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != tt.want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.want, stderr)
			}
			if stdout != "" || stderr == "" {
				t.Errorf("stdout = %q, stderr = %q: want a diagnostic on stderr only", stdout, stderr)
			}
		})
	}
}

func TestGetHelpHasExample(t *testing.T) {
	code, stdout, stderr := run(t, "get", "--help")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "gedcom get family.ged @I1@") {
		t.Errorf("help has no example:\n%s", stdout)
	}
	if !strings.Contains(stdout, "\"-\" reads more\nxrefs from stdin") || !strings.Contains(stdout, "| gedcom get family.ged -") {
		t.Errorf("help does not describe \"-\":\n%s", stdout)
	}
}

// TestGetStdin checks "-": xrefs read from stdin print exactly as the same
// xrefs given as arguments, where "-" stands among them.
func TestGetStdin(t *testing.T) {
	tests := []struct {
		name, stdin string
		args, same  []string
	}{
		{"stdin alone", "@I1@\n@F1@\n", []string{"-"}, []string{"@I1@", "@F1@"}},
		{"among arguments", "I2\n", []string{"@I1@", "-", "HEAD"}, []string{"@I1@", "I2", "HEAD"}},
		{"spaces and newlines", "I2 F1\n  I3\n", []string{"-"}, []string{"I2", "F1", "I3"}},
	}
	for _, tt := range tests {
		for _, format := range []string{formatText, formatJSON} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				_, want, _ := run(t, append([]string{"get", "--format", format, records}, tt.same...)...)
				code, stdout, stderr := runStdin(t, tt.stdin, append([]string{"get", "--format", format, records}, tt.args...)...)
				if code != ExitOK || stderr != "" {
					t.Fatalf("exit = %d, stderr = %q", code, stderr)
				}
				if want == "" || stdout != want {
					t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
				}
			})
		}
	}
	_, stdout, _ := runStdin(t, "I2\n", "get", records, "@I1@", "-", "HEAD")
	i1, i2, head := strings.Index(stdout, "0 @I1@ INDI"), strings.Index(stdout, "0 @I2@ INDI"), strings.Index(stdout, "0 HEAD")
	if i1 != 0 || i2 <= i1 || head <= i2 {
		t.Errorf("want @I1@, then @I2@, then the header:\n%s", stdout)
	}
}

func TestGetStdinErrors(t *testing.T) {
	tests := []struct {
		name, stdin, wantErr string
		args                 []string
		want                 int
	}{
		{"missing xref", "I1\nNOPE\n", "no such record: @NOPE@\n", []string{"get", records, "-"}, ExitError},
		{"empty stdin", "", "no xrefs on stdin", []string{"get", records, "-"}, ExitError},
		{"stdin twice", "I1", `"-" may be given only once`, []string{"get", records, "-", "-"}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runStdin(t, tt.stdin, tt.args...)
			if code != tt.want || stdout != "" || !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("exit = %d, stdout = %q, stderr = %q; want exit %d, stderr with %q", code, stdout, stderr, tt.want, tt.wantErr)
			}
		})
	}
}

// everyType holds one record of every type get's JSON is pinned on. A NOTE
// record is not valid GEDCOM 7.0, but the file is decoded all the same.
const everyType = "testdata/every-type.ged"

// everyTypeArgs names every record in everyType, in file order.
var everyTypeArgs = []string{"HEAD", "@U1@", "@I1@", "@I2@", "@F1@", "@S1@", "@R1@", "@O1@", "@N1@", "@N2@"}

// TestGetJSONGolden pins get's JSON for one record of every type, so a
// gedcom-go upgrade that changes it fails. Run with -update to rewrite it.
func TestGetJSONGolden(t *testing.T) {
	const golden = "testdata/every-type.json"
	code, stdout, stderr := run(t, append([]string{"get", "--format", "json", everyType}, everyTypeArgs...)...)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	checkGolden(t, golden, stdout)
}

// TestGetJSONKeysLowercase checks that no key in get's JSON, at any depth,
// starts with a capital letter.
func TestGetJSONKeysLowercase(t *testing.T) {
	_, stdout, _ := run(t, append([]string{"get", "--format", "json", everyType}, everyTypeArgs...)...)
	var got any
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "" || unicode.IsUpper(rune(key[0])) {
					t.Errorf("key %q starts with a capital letter", key)
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(got)
}

// TestGetJSONRecoversLines checks that every line of every record, with its
// tag, value or pointer and line number, can be rebuilt from get's JSON.
func TestGetJSONRecoversLines(t *testing.T) {
	_, stdout, _ := run(t, append([]string{"get", "--format", "json", everyType}, everyTypeArgs...)...)
	var got []recordJSON
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	fileLines := strings.Split(strings.TrimSuffix(readFile(t, everyType), "0 TRLR\n"), "\n")
	fileLines = fileLines[:len(fileLines)-1]
	seen := 0
	check := func(line int, rebuilt string) {
		seen++
		if line < 1 || line > len(fileLines) || fileLines[line-1] != rebuilt {
			t.Errorf("line %d rebuilt as %q", line, rebuilt)
		}
	}
	join := func(fields ...string) string {
		return strings.Join(slices.DeleteFunc(fields, func(f string) bool { return f == "" }), " ")
	}
	var walk func(level int, lines []*lineJSON)
	walk = func(level int, lines []*lineJSON) {
		for _, l := range lines {
			check(int(l.Line), join(strconv.Itoa(level), string(l.XRef), l.Tag, string(l.Value), string(l.Pointer)))
			walk(level+1, l.Substructures)
		}
	}
	for _, record := range got {
		check(int(record.Line), join("0", string(record.XRef), record.Type, string(record.Value)))
		walk(1, record.Substructures)
	}
	if seen != len(fileLines) {
		t.Errorf("rebuilt %d lines, want the file's %d", seen, len(fileLines))
	}
}

// TestGetTextAllTypes checks that the text output of every record in everyType
// is the file's own lines, as it was before get's JSON had a shape of its own.
func TestGetTextAllTypes(t *testing.T) {
	code, stdout, stderr := run(t, append([]string{"get", everyType}, everyTypeArgs...)...)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := strings.TrimSuffix(readFile(t, everyType), "0 TRLR\n"); stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}
}

// TestGetJSONOwnTypes checks that writeRecordsJSON hands writeJSON only types
// this package declares: no gedcom-go struct, and no interface one could hide
// in, at any depth of recordJSON.
func TestGetJSONOwnTypes(t *testing.T) {
	own := reflect.TypeOf(recordJSON{}).PkgPath()
	seen := map[reflect.Type]bool{}
	var walk func(typ reflect.Type)
	walk = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		if typ.PkgPath() != "" && typ.PkgPath() != own {
			t.Errorf("%s reaches writeJSON from get", typ)
		}
		switch typ.Kind() {
		case reflect.Interface, reflect.Map:
			t.Errorf("%s could hold a library type", typ)
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(typ.Elem())
		case reflect.Struct:
			for i := range typ.NumField() {
				walk(typ.Field(i).Type)
			}
		}
	}
	walk(reflect.TypeOf([]*recordJSON{}))
}

// TestGetJSONRedactedLines checks that a record --redact-living replaced is
// written as the lines the text output prints for it, with a null line
// number.
func TestGetJSONRedactedLines(t *testing.T) {
	code, stdout, stderr := run(t, "get", "--redact-living", "--format", "json", living, "@I3@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	numbered := regexp.MustCompile(`"line": \d`)
	if !strings.Contains(stdout, `"value": "Living"`) || numbered.MatchString(stdout) {
		t.Errorf("unexpected output:\n%s", stdout)
	}
	// A redacted note is only its level-0 line, with a value the file lacks.
	_, stdout, _ = run(t, "get", "--redact-living", "--format", "json", living, "@N1@")
	if !strings.Contains(stdout, `"value": "Living"`) || numbered.MatchString(stdout) {
		t.Errorf("unexpected output:\n%s", stdout)
	}
}

// TestGetJSONRedactedNoPrivateText runs get --format json --redact-living over
// every record type redactDocument replaces (INDI, FAM, NOTE and 7.0 SNOTE)
// and checks that none of the living person's text reaches the JSON. It holds
// the invariant newRecordJSON relies on: a redacted record has no tags.
func TestGetJSONRedactedNoPrivateText(t *testing.T) {
	private := []string{"Priya", "Hidden", "12 MAR 1985", "Secretville", "Quietharbor", "7 JUL 2010", "Private note text", "Private inline text"}
	tests := map[string]struct {
		data  string
		xrefs []string
	}{
		"5.5.1": {"0 HEAD\n1 GEDC\n2 VERS 5.5.1\n" +
			"0 @I1@ INDI\n1 NAME Priya /Hidden/\n1 SEX F\n1 BIRT\n2 DATE 12 MAR 1985\n2 PLAC Secretville\n1 NOTE @N1@\n1 NOTE Private inline text\n1 FAMS @F1@\n" +
			"0 @F1@ FAM\n1 WIFE @I1@\n1 MARR\n2 DATE 7 JUL 2010\n2 PLAC Quietharbor\n" +
			"0 @N1@ NOTE Private note text\n0 TRLR\n", []string{"@I1@", "@F1@", "@N1@"}},
		"7.0": {"0 HEAD\n1 GEDC\n2 VERS 7.0\n" +
			"0 @I1@ INDI\n1 NAME Priya /Hidden/\n1 SEX F\n1 BIRT\n2 DATE 12 MAR 1985\n2 PLAC Secretville\n1 SNOTE @N1@\n1 NOTE Private inline text\n1 FAMS @F1@\n" +
			"0 @F1@ FAM\n1 WIFE @I1@\n1 MARR\n2 DATE 7 JUL 2010\n2 PLAC Quietharbor\n" +
			"0 @N1@ SNOTE Private note text\n0 TRLR\n", []string{"@I1@", "@F1@", "@N1@"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			path := writeTemp(t, "living.ged", tt.data)
			// Without --redact-living, the private text is there to hide.
			_, plain, _ := run(t, append([]string{"get", "--format", "json", "--reference-year", referenceYear, path}, tt.xrefs...)...)
			for _, s := range private {
				if !strings.Contains(plain, s) {
					t.Fatalf("unredacted JSON lacks %q, so the check below proves nothing:\n%s", s, plain)
				}
			}
			code, stdout, stderr := run(t, append([]string{"get", "--format", "json", "--redact-living", "--reference-year", referenceYear, path}, tt.xrefs...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			for _, s := range private {
				if strings.Contains(stdout, s) {
					t.Errorf("redacted JSON holds %q:\n%s", s, stdout)
				}
			}
		})
	}
}

// TestGetJSONLevelZeroOnly checks that a record that is only its level-0 line
// keeps that line's number.
func TestGetJSONLevelZeroOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bare.ged")
	const data = "0 HEAD\n1 GEDC\n2 VERS 7.0\n0 @X1@ _CUST\n0 @N1@ SNOTE Just text\n0 TRLR\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "get", "--format", "json", path, "@X1@", "@N1@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []recordJSON
	if err := unmarshalKey([]byte(stdout), "records", &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	want := []recordJSON{{Type: "_CUST", XRef: "@X1@", Line: 4, Substructures: []*lineJSON{}}, {Type: "SNOTE", XRef: "@N1@", Value: "Just text", Line: 5, Substructures: []*lineJSON{}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// TestGetDefinedTwice checks that get, like refs and delete, refuses an xref
// the file defines more than once, exit 3, printing nothing: which record
// it means is a guess.
func TestGetDefinedTwice(t *testing.T) {
	dup := writeTemp(t, "dup.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @I1@ INDI\n1 NAME Ada /Example/\n0 @I1@ INDI\n1 NAME Ben /Example/\n0 @F1@ FAM\n1 WIFE @I1@\n0 TRLR\n")
	for _, cmd := range []string{"get", "refs"} {
		code, stdout, stderr := run(t, cmd, dup, "@F1@", "I1")
		if code != ExitError || stdout != "" || !strings.Contains(stderr, "defines @I1@ more than once") {
			t.Errorf("%s: exit = %d, stdout = %q, stderr = %q", cmd, code, stdout, stderr)
		}
	}
	if code, _, stderr := run(t, "get", dup, "@F1@"); code != ExitOK {
		t.Errorf("an xref defined once: exit = %d, stderr = %q", code, stderr)
	}
}
