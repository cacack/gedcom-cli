package cli

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cacack/gedcom-go/v3/gedcom"
)

// lineage is a synthetic tree with pedigree collapse: Ann's parents Bert and
// Cleo are cousins, so Hal and Ida are her great-grandparents twice over.
const lineage = "testdata/lineage.ged"

const (
	ancestorsOfI1 = "1\t@I2@\tBert /Example/\t1920\t1990\tfalse\n" +
		"1\t@I3@\tCleo /Sample/\t\t\ttrue\n" +
		"2\t@I4@\tDan /Example/\t\t\ttrue\n" +
		"2\t@I5@\tEva /Other/\t\t\ttrue\n" +
		"2\t@I7@\tGus /Sample/\t\t\ttrue\n" +
		"2\t@I6@\tFaye /Example/\t\t\ttrue\n" +
		"3\t@I8@\tHal /Example/\t1850\t\tfalse\n" +
		"3\t@I9@\tIda /Example/\t\t\ttrue\n"
	descendantsOfI8 = "1\t@I4@\tDan /Example/\t\t\ttrue\n" +
		"1\t@I6@\tFaye /Example/\t\t\ttrue\n" +
		"2\t@I2@\tBert /Example/\t1920\t1990\tfalse\n" +
		"2\t@I3@\tCleo /Sample/\t\t\ttrue\n" +
		"3\t@I1@\tAnn /Example/\t1950\t\ttrue\n"
)

// firstLines is the first n lines of text.
func firstLines(text string, n int) string {
	lines := strings.SplitAfter(text, "\n")
	return strings.Join(lines[:n], "")
}

func TestWalkText(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"ancestors, pedigree collapse listed once", []string{"ancestors", lineage, "@I1@"}, ancestorsOfI1},
		{"ancestors, bare xref", []string{"ancestors", lineage, "I1"}, ancestorsOfI1},
		{"ancestors, generations 0 is all", []string{"ancestors", "--generations", "0", lineage, "@I1@"}, ancestorsOfI1},
		{"ancestors, generations 1", []string{"ancestors", "--generations", "1", lineage, "@I1@"}, firstLines(ancestorsOfI1, 2)},
		{"ancestors, generations 2", []string{"ancestors", "--generations", "2", lineage, "@I1@"}, firstLines(ancestorsOfI1, 6)},
		{"ancestors, none", []string{"ancestors", lineage, "@I8@"}, ""},
		{"descendants, pedigree collapse listed once", []string{"descendants", lineage, "@I8@"}, descendantsOfI8},
		{"descendants, generations 2", []string{"descendants", "--generations", "2", lineage, "@I8@"}, firstLines(descendantsOfI8, 4)},
		{"descendants, none", []string{"descendants", lineage, "@I1@"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append(tt.args, "--reference-year", referenceYear)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
}

func TestWalkJSON(t *testing.T) {
	code, stdout, stderr := run(t, "descendants", "--format", "json", "--reference-year", referenceYear, lineage, "@I8@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]any
	if err := unmarshalKey([]byte(stdout), "descendants", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := []map[string]any{
		{"generation": float64(1), "xref": "@I4@", "name": "Dan /Example/", "birth": nil, "death": nil, "living": true},
		{"generation": float64(1), "xref": "@I6@", "name": "Faye /Example/", "birth": nil, "death": nil, "living": true},
		{"generation": float64(2), "xref": "@I2@", "name": "Bert /Example/", "birth": "1920", "death": "1990", "living": false},
		{"generation": float64(2), "xref": "@I3@", "name": "Cleo /Sample/", "birth": nil, "death": nil, "living": true},
		{"generation": float64(3), "xref": "@I1@", "name": "Ann /Example/", "birth": "1950", "death": nil, "living": true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

// TestWalkRedactLiving checks that --redact-living hides a presumed-living
// relative's name and dates, keeping the xref.
func TestWalkRedactLiving(t *testing.T) {
	code, stdout, stderr := run(t, "descendants", "--redact-living", "--generations", "3", "--reference-year", referenceYear, lineage, "@I2@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "1\t@I1@\tLiving\t\t\ttrue\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestWalkJSONEmpty checks that no relatives is an empty array, not null.
func TestWalkJSONEmpty(t *testing.T) {
	code, stdout, stderr := run(t, "ancestors", "--format", "json", lineage, "@I8@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "{\n  \"ancestors\": []\n}\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// oneWay is the shape of a real file: @I2@ has a FAMS link to @F2@, which
// names @I3@ and @I4@, and @I6@ a FAMC link to @F2@, which does not name her
// as a child. From the family's side, @F1@ names @I7@ as a child, who has no
// FAMC link back.
const oneWay = "testdata/one-way.ged"

// TestOneWayLinks checks that ancestors, descendants and relatives all ignore
// a family link only one side records, and that the help of each says so.
func TestOneWayLinks(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"descendants, one-way FAMS", []string{"descendants", oneWay, "I1"}, "1\t@I2@\tChild /A/\t\t\ttrue\n"},
		{"ancestors, one-way FAMS", []string{"ancestors", oneWay, "I5"}, "1\t@I3@\tHusband /B/\t\t\ttrue\n1\t@I4@\tWife /B/\t\t\ttrue\n"},
		{"ancestors, one-way FAMC", []string{"ancestors", oneWay, "I6"}, ""},
		{"relatives, one-way FAMS", []string{"relatives", oneWay, "I2"}, "self\t\t@I2@\tChild /A/\t\t\t\t\nparent\t@F1@\t@I1@\tParent /A/\t\t\t\t\n"},
		{"relatives, one-way FAMC", []string{"relatives", oneWay, "I6"}, "self\t\t@I6@\tStray /C/\t\t\t\t\n"},
		{"ancestors, one-way CHIL", []string{"ancestors", oneWay, "I7"}, ""},
		{"relatives, one-way CHIL", []string{"relatives", oneWay, "I1"}, "self\t\t@I1@\tParent /A/\t\t\t\t\nchild\t@F1@\t@I2@\tChild /A/\t\t\t\t\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
	for _, name := range []string{"ancestors", "descendants", "relatives"} {
		code, stdout, _ := run(t, name, "--help")
		if code != ExitOK || !strings.Contains(stdout, linkRule) {
			t.Errorf("%s --help: exit = %d, does not state the link rule:\n%s", name, code, stdout)
		}
	}
}

// TestRelativeRowsSkipsUnresolved checks that a walk result naming no
// individual is skipped, not dereferenced.
func TestRelativeRowsSkipsUnresolved(t *testing.T) {
	doc, err := decodeFile(lineage)
	if err != nil {
		t.Fatal(err)
	}
	rows := relativeRows(doc, nil, []gedcom.Relative{{XRef: "@I99@", Generation: 1}, {XRef: "@I2@", Generation: 1}}, nil)
	if len(rows) != 1 || rows[0].(relativeRow).XRef != "@I2@" {
		t.Errorf("rows = %+v, want only @I2@", rows)
	}
}

func TestWalkErrors(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"unknown xref", []string{"ancestors", lineage, "@I99@"}, ExitError, "no such record: @I99@"},
		{"unknown bare xref", []string{"descendants", lineage, "I99"}, ExitError, "no such record: @I99@"},
		{"not an individual", []string{"descendants", lineage, "@F1@"}, ExitError, "@F1@ is not an individual"},
		{"negative generations", []string{"ancestors", "--generations", "-1", lineage, "@I1@"}, ExitUsage, "invalid --generations -1"},
		{"missing xref", []string{"ancestors", lineage}, ExitUsage, "accepts 2 arg(s)"},
		{"missing file", []string{"descendants", "testdata/does-not-exist.ged", "@I1@"}, ExitError, "does-not-exist.ged"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != tt.code {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing on failure", stdout)
			}
			if !strings.Contains(stderr, tt.stderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.stderr)
			}
		})
	}
}

// pedigree is a synthetic file where John (@I1@) is a birth child of Richard
// and Mary (@F1@, PEDI BIRTH) and a stepchild of Peter and Mary (@F2@, PEDI
// OTHER). Peter, ten years old at John's birth, has a father Otto and a son
// Paul by another wife (no PEDI); Richard has a son Hal by another wife; John
// has a daughter Kim.
const pedigree = "testdata/pedigree.ged"

// TestAncestorsBirthLinks checks that ancestors follows birth links only, so
// a step-parent and his own ancestors are left out, unless --all-links is
// given; and that the help says so.
func TestAncestorsBirthLinks(t *testing.T) {
	const birth = "1\t@I2@\tRichard /Example/\t1920\t\ttrue\n" +
		"1\t@I3@\tMary /Sample/\t1925\t\ttrue\n"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"birth links by default", []string{"ancestors", pedigree, "@I1@"}, birth},
		{"all links", []string{"ancestors", "--all-links", pedigree, "@I1@"}, birth +
			"1\t@I4@\tPeter /Placeholder/\t1940\t\ttrue\n" +
			"2\t@I5@\tOtto /Placeholder/\t\t\ttrue\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append(tt.args, "--reference-year", referenceYear)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}

	code, stdout, stderr := run(t, "ancestors", "--format", "json", "--reference-year", referenceYear, pedigree, "@I1@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("json: exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]any
	if err := unmarshalKey([]byte(stdout), "ancestors", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(got) != 2 || got[0]["xref"] != "@I2@" || got[1]["xref"] != "@I3@" {
		t.Errorf("json = %v, want Richard and Mary only", got)
	}

	_, help, _ := run(t, "ancestors", "--help")
	for _, want := range []string{"Only birth links are followed", "--all-links"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not say %q:\n%s", want, help)
		}
	}
}

// TestDescendantsBirthLinks checks that descendants follows birth links only,
// so a stepchild and everyone reached only through him are left out, unless
// --all-links is given; that a PEDI BIRTH or un-PEDI'd child is listed either
// way; and that the help says so.
func TestDescendantsBirthLinks(t *testing.T) {
	const (
		john = "1\t@I1@\tJohn /Example/\t1950\t\ttrue\n"
		paul = "1\t@I7@\tPaul /Placeholder/\t\t\ttrue\n"
		kim  = "2\t@I10@\tKim /Example/\t\t\ttrue\n"
	)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"stepchild left out by default", []string{"descendants", pedigree, "@I4@"}, paul},
		{"stepchild with all links", []string{"descendants", "--all-links", pedigree, "@I4@"}, john + paul + kim},
		{"birth child by default", []string{"descendants", pedigree, "@I3@"}, john + kim},
		{"birth child with all links", []string{"descendants", "--all-links", pedigree, "@I3@"}, john + kim},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append(tt.args, "--reference-year", referenceYear)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}

	for _, tt := range []struct {
		flags []string
		want  []string
	}{
		{nil, []string{"@I7@"}},
		{[]string{"--all-links"}, []string{"@I1@", "@I7@", "@I10@"}},
	} {
		args := append([]string{"descendants", "--format", "json", "--reference-year", referenceYear}, tt.flags...)
		code, stdout, stderr := run(t, append(args, pedigree, "@I4@")...)
		if code != ExitOK || stderr != "" {
			t.Fatalf("json %v: exit = %d, stderr = %q", tt.flags, code, stderr)
		}
		var got []map[string]any
		if err := unmarshalKey([]byte(stdout), "descendants", &got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
		}
		var xrefs []string
		for _, r := range got {
			xref, _ := r["xref"].(string)
			xrefs = append(xrefs, xref)
		}
		if !reflect.DeepEqual(xrefs, tt.want) {
			t.Errorf("json %v xrefs = %v, want %v", tt.flags, xrefs, tt.want)
		}
	}

	_, help, _ := run(t, "descendants", "--help")
	for _, want := range []string{"Only birth links are followed", "such as a stepchild", "--all-links"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not say %q:\n%s", want, help)
		}
	}
}

// ahnentafelOfI1 is lineage's Ahnentafel from Ann: Hal and Ida, her
// great-grandparents twice over, are listed in full at 8 and 9, and their
// numbers through Cleo, 14 and 15, refer to those.
const ahnentafelOfI1 = "1\t0\t@I1@\tAnn /Example/\t1950\t\ttrue\t\n" +
	"2\t1\t@I2@\tBert /Example/\t1920\t1990\tfalse\t\n" +
	"3\t1\t@I3@\tCleo /Sample/\t\t\ttrue\t\n" +
	"4\t2\t@I4@\tDan /Example/\t\t\ttrue\t\n" +
	"5\t2\t@I5@\tEva /Other/\t\t\ttrue\t\n" +
	"6\t2\t@I7@\tGus /Sample/\t\t\ttrue\t\n" +
	"7\t2\t@I6@\tFaye /Example/\t\t\ttrue\t\n" +
	"8\t3\t@I8@\tHal /Example/\t1850\t\tfalse\t\n" +
	"9\t3\t@I9@\tIda /Example/\t\t\ttrue\t\n" +
	"14\t3\t@I8@\tHal /Example/\t\t\tfalse\tsee 8\n" +
	"15\t3\t@I9@\tIda /Example/\t\t\ttrue\tsee 9\n"

// TestAncestorsAhnentafel checks --number ahnentafel's numbering and order,
// its rows for pedigree collapse, its gaps for an unknown mother, and that
// the help states the rules.
func TestAncestorsAhnentafel(t *testing.T) {
	lines := strings.SplitAfter(ahnentafelOfI1, "\n")
	// lineage with Ann's mother unknown: Cleo's number 3 and her ancestors'
	// 6, 7, 14 and 15 are gone, and the rest are unchanged.
	noMother := writeTemp(t, "no-mother.ged", strings.Replace(readFile(t, lineage), "1 WIFE @I3@\n", "", 1))
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"three generations", []string{"--generations", "2", lineage, "@I1@"}, firstLines(ahnentafelOfI1, 7)},
		{"pedigree collapse", []string{lineage, "I1"}, ahnentafelOfI1},
		{"unknown mother", []string{noMother, "@I1@"}, lines[0] + lines[1] + lines[3] + lines[4] + lines[7] + lines[8]},
		{"no ancestors", []string{lineage, "@I8@"}, "1\t0\t@I8@\tHal /Example/\t1850\t\tfalse\t\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"ancestors", "--number", "ahnentafel", "--reference-year", referenceYear}, tt.args...)
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}

	code, stdout, stderr := run(t, "ancestors", "--number", "ahnentafel", "--format", "json", "--reference-year", referenceYear, lineage, "@I1@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("json: exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]any
	if err := unmarshalKey([]byte(stdout), "ancestors", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(got) != len(lines)-1 {
		t.Fatalf("json has %d rows, want %d:\n%s", len(got), len(lines)-1, stdout)
	}
	for k, r := range got {
		fields := strings.Split(strings.TrimSuffix(lines[k], "\n"), "\t")
		if no := fmt.Sprint(r["number"]); no != fields[0] || r["xref"] != fields[2] {
			t.Errorf("json row %d = %v, want number %s, xref %s", k, r, fields[0], fields[2])
		}
		want := any(nil)
		if see, ok := strings.CutPrefix(fields[7], "see "); ok {
			n, _ := strconv.Atoi(see)
			want = map[string]any{"number": float64(n)}
		}
		if !reflect.DeepEqual(r["see"], want) {
			t.Errorf("json row %d see = %v, want %v", k, r["see"], want)
		}
	}
	if want := (map[string]any{"number": float64(14), "generation": float64(3), "xref": "@I8@", "name": "Hal /Example/", "birth": nil, "death": nil, "living": false, "see": map[string]any{"number": float64(8)}}); !reflect.DeepEqual(got[9], want) {
		t.Errorf("json row 9 = %v, want %v", got[9], want)
	}

	_, help, _ := run(t, "ancestors", "--help")
	if !strings.Contains(help, ahnentafelRule) {
		t.Errorf("help does not state the Ahnentafel rule:\n%s", help)
	}
}

// TestAncestorsAhnentafelErrors checks the usage errors of --number.
func TestAncestorsAhnentafelErrors(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		stderr string
	}{
		{"unknown numbering", []string{"--number", "sosa", lineage, "@I1@"}, `invalid --number "sosa": want ahnentafel`},
		{"all links", []string{"--number", "ahnentafel", "--all-links", lineage, "@I1@"}, "cannot be given with --all-links"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"ancestors"}, tt.args...)...)
			if code != ExitUsage || stdout != "" || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("exit = %d, stdout = %q, stderr = %q, want %d and %q", code, stdout, stderr, ExitUsage, tt.stderr)
			}
		})
	}
}

// TestAhnentafelRowsTooDeep checks that an ancestry deeper than an int64's
// numbers reach is an error, not a wrapped number.
func TestAhnentafelRowsTooDeep(t *testing.T) {
	var b strings.Builder
	b.WriteString("0 HEAD\n1 GEDC\n2 VERS 5.5.1\n")
	const n = maxAhnentafelGenerations + 2
	for k := 0; k < n; k++ {
		fmt.Fprintf(&b, "0 @I%d@ INDI\n1 NAME P%d /Deep/\n", k, k)
		if k > 0 {
			fmt.Fprintf(&b, "1 FAMS @F%d@\n", k-1)
		}
		if k < n-1 {
			fmt.Fprintf(&b, "1 FAMC @F%d@\n", k)
		}
	}
	for k := 0; k < n-1; k++ {
		fmt.Fprintf(&b, "0 @F%d@ FAM\n1 HUSB @I%d@\n1 CHIL @I%d@\n", k, k+1, k)
	}
	b.WriteString("0 TRLR\n")
	deep := writeTemp(t, "deep.ged", b.String())
	code, stdout, stderr := run(t, "ancestors", "--number", "ahnentafel", deep, "@I0@")
	if code != ExitError || stdout != "" || !strings.Contains(stderr, "too deep to number") {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	code, _, stderr = run(t, "ancestors", "--number", "ahnentafel", "--generations", strconv.Itoa(maxAhnentafelGenerations), deep, "@I0@")
	if code != ExitOK {
		t.Errorf("--generations 62: exit = %d, stderr = %q", code, stderr)
	}
}

// evidenceFile is a synthetic tree for ancestors --evidence: John has two
// record-level citations, one rated, and a citation under BIRT that is not
// counted; Mary's one citation carries the rating tags only beneath another
// extension, so it is not rated, and she has an adoptive FAMC before her
// birth FAMC.
const evidenceFile = "testdata/evidence.ged"

// TestAncestorsEvidence checks --evidence's fields in text, with --all-links
// and with --number ahnentafel, and that its help states the rule.
func TestAncestorsEvidence(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"birth links", nil,
			"1\t@I2@\tJohn /Example/\t1900\t\tfalse\t2\t1\t@F2@\tbirth\tproven\n" +
				"1\t@I3@\tMary /Sample/\t\t\ttrue\t1\t0\t@F4@\t\t\n" +
				"2\t@I4@\tAdam /Example/\t\t\tfalse\t0\t0\t\t\t\n" +
				"2\t@I6@\tRose /Sample/\t\t\ttrue\t0\t0\t\t\t\n"},
		{"all links", []string{"--all-links"},
			"1\t@I2@\tJohn /Example/\t1900\t\tfalse\t2\t1\t@F2@\tbirth\tproven\n" +
				"1\t@I3@\tMary /Sample/\t\t\ttrue\t1\t0\t@F3@\tadopted\tchallenged\n" +
				"2\t@I4@\tAdam /Example/\t\t\tfalse\t0\t0\t\t\t\n" +
				"2\t@I5@\tSam /Step/\t\t\ttrue\t0\t0\t\t\t\n" +
				"2\t@I6@\tRose /Sample/\t\t\ttrue\t0\t0\t\t\t\n"},
		{"ahnentafel", []string{"--number", "ahnentafel"},
			"1\t0\t@I1@\tAnn /Example/\t\t\ttrue\t\t0\t0\t@F1@\t\t\n" +
				"2\t1\t@I2@\tJohn /Example/\t1900\t\tfalse\t\t2\t1\t@F2@\tbirth\tproven\n" +
				"3\t1\t@I3@\tMary /Sample/\t\t\ttrue\t\t1\t0\t@F4@\t\t\n" +
				"4\t2\t@I4@\tAdam /Example/\t\t\tfalse\t\t0\t0\t\t\t\n" +
				"7\t2\t@I6@\tRose /Sample/\t\t\ttrue\t\t0\t0\t\t\t\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"ancestors", "--evidence", "--reference-year", referenceYear}, tt.args...), evidenceFile, "@I1@")
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}

	_, help, _ := run(t, "ancestors", "--help")
	if !strings.Contains(help, evidenceRule) {
		t.Errorf("help does not state the evidence rule:\n%s", help)
	}
}

// TestAncestorsEvidenceCollapse checks that with --number ahnentafel a
// "see N" row for pedigree collapse repeats none of --evidence's fields, so a
// sum over the JSON rows counts each person's citations once.
func TestAncestorsEvidenceCollapse(t *testing.T) {
	// lineage with Hal, reached twice, given a citation and a parent family.
	data := strings.Replace(readFile(t, lineage), "1 NAME Hal /Example/\n", "1 NAME Hal /Example/\n1 SOUR @S1@\n1 FAMC @F5@\n", 1)
	data = strings.Replace(data, "0 TRLR\n", "0 @I10@ INDI\n1 NAME Ivo /Example/\n1 FAMS @F5@\n0 @F5@ FAM\n1 HUSB @I10@\n1 CHIL @I8@\n0 @S1@ SOUR\n1 TITL Register\n0 TRLR\n", 1)
	path := writeTemp(t, "collapse.ged", data)
	code, stdout, stderr := run(t, "ancestors", "--evidence", "--number", "ahnentafel", "--format", "json", "--reference-year", referenceYear, path, "@I1@")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]any
	if err := unmarshalKey([]byte(stdout), "ancestors", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	rows := map[float64]map[string]any{}
	citations := 0.0
	for _, r := range got {
		rows[r["number"].(float64)] = r
		if n, ok := r["citation_count"].(float64); ok {
			citations += n
		}
	}
	if r := rows[8]; r["xref"] != "@I8@" || r["citation_count"] != float64(1) || r["family"] != "@F5@" {
		t.Errorf("Hal's full row = %v, want 1 citation and family @F5@", r)
	}
	want := map[string]any{"citation_count": nil, "rated_citation_count": nil, "family": nil, "pedigree": nil, "link_status": nil}
	r := rows[14]
	if r["xref"] != "@I8@" || !reflect.DeepEqual(r["see"], map[string]any{"number": float64(8)}) {
		t.Fatalf("row 14 = %v, want Hal's see 8 row", r)
	}
	for k, v := range want {
		if r[k] != v {
			t.Errorf("see 8 row %s = %v, want %v", k, r[k], v)
		}
	}
	if citations != 1 {
		t.Errorf("citations sum to %v over the rows, want 1", citations)
	}
}

// TestAncestorsEvidenceJSON checks --evidence's JSON keys, with and without
// --number ahnentafel, and that without it the keys are absent.
func TestAncestorsEvidenceJSON(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want map[string]any
	}{
		{"walk", []string{"--evidence"},
			map[string]any{"generation": float64(1), "xref": "@I2@", "name": "John /Example/", "birth": "1900", "death": nil, "living": false,
				"citation_count": float64(2), "rated_citation_count": float64(1), "family": "@F2@", "pedigree": "birth", "link_status": "proven"}},
		{"ahnentafel", []string{"--evidence", "--number", "ahnentafel"},
			map[string]any{"number": float64(2), "generation": float64(1), "xref": "@I2@", "name": "John /Example/", "birth": "1900", "death": nil, "living": false, "see": nil,
				"citation_count": float64(2), "rated_citation_count": float64(1), "family": "@F2@", "pedigree": "birth", "link_status": "proven"}},
		{"no evidence", nil,
			map[string]any{"generation": float64(1), "xref": "@I2@", "name": "John /Example/", "birth": "1900", "death": nil, "living": false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"ancestors", "--format", "json", "--reference-year", referenceYear}, tt.args...), evidenceFile, "@I1@")
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			var got []map[string]any
			if err := unmarshalKey([]byte(stdout), "ancestors", &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
			}
			var john map[string]any
			for _, r := range got {
				if r["xref"] == "@I2@" {
					john = r
				}
			}
			if !reflect.DeepEqual(john, tt.want) {
				t.Errorf("John's row = %v\nwant %v", john, tt.want)
			}
		})
	}
}

// TestGenerationsBeyondThePerson holds every --generations to one count, the
// generations beyond the person, said in the same words in each help.
func TestGenerationsBeyondThePerson(t *testing.T) {
	generation := regexp.MustCompile(`"generation": (\d+)`)
	box := regexp.MustCompile(`"number": (\d+)`)
	for _, args := range [][]string{
		{"ancestors", chartPedigree, "@I1@"},
		{"descendants", lineage, "@I8@"},
		{"chart", "descendants", chartDescendants, "@I1@"},
		{"chart", "fan", chartPedigree, "@I1@"},
		{"chart", "pedigree", chartPedigree, "@I1@"},
	} {
		name := strings.Join(args[:len(args)-2], " ")
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"--format", "json", "--generations", "2"}, args...)...)
			if code != ExitOK {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			// A pedigree chart numbers its boxes, 4 to 7 two generations on.
			re, want := generation, 2
			if name == "chart pedigree" {
				re, want = box, 7
			}
			last := 0
			for _, m := range re.FindAllStringSubmatch(stdout, -1) {
				n, _ := strconv.Atoi(m[1])
				last = max(last, n)
			}
			if last != want {
				t.Errorf("--generations 2: the last is %d, want %d:\n%s", last, want, stdout)
			}
			_, help, _ := run(t, append(args[:len(args)-2:len(args)-2], "--help")...)
			if n := strings.Count(help, generationsBeyond); n != 2 {
				t.Errorf("help says %q %d times, want twice: in its text and in --generations'", generationsBeyond, n)
			}
		})
	}
}
