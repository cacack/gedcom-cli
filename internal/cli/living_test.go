package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// living is a fixture of five people: Ann (died) and Bob (born more than 110
// years before referenceYear) are not presumed living; Cleo, Dirk (no dates)
// and Esme are. Cleo's and Dirk's family, and the note Cleo points to, are
// hidden by --redact-living with them.
const living = "testdata/living.ged"

// referenceYear fixes the living test, so the tests do not depend on the clock.
const referenceYear = "2026"

// tempDir matches a directory t.TempDir made: the test's name, random digits
// and a three-digit count.
var tempDir = regexp.MustCompile(`Test\w+[/\\]+\d{3}`)

// withoutTempDirs replaces each temporary directory named in s. Output names
// the files a command read and wrote, and the random digits in a temporary
// path now and then spell a year a test checks is hidden.
func withoutTempDirs(s string) string { return tempDir.ReplaceAllString(s, "TMP") }

// livingDetails is everything the living fixture says about the living: no
// --redact-living output may contain any of it.
var livingDetails = []string{
	"Cleo", "Dirk", "Esme", // names
	"1950", "1975", "1980", // dates
	"Hiddenvale",                                          // places
	"Secret Lane",                                         // address
	"Private note", "Inline note", "not GEDCOM", "31 FEB", // notes, a raw line, a quoted date
}

func TestListLiving(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []bool // per individual, in file order
	}{
		{"default threshold", nil, []bool{false, false, true, true, true}},
		// With 50 years, Cleo's birth and her family's marriage (Dirk's) are old.
		{"living-years", []string{"--living-years", "50"}, []bool{false, false, false, false, true}},
		// Bob, born 1902 with no death, was within 110 years in 2000.
		{"reference-year", []string{"--reference-year", "2000"}, []bool{false, true, true, true, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"list", "--reference-year", referenceYear}, tt.args...)
			args = append(args, living, "indi")
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
			if len(lines) != len(tt.want) {
				t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(tt.want), stdout)
			}
			for i, line := range lines {
				fields := strings.Split(line, "\t")
				if got, want := fields[len(fields)-1], map[bool]string{true: "true", false: "false"}[tt.want[i]]; got != want {
					t.Errorf("line %d: last column = %q, want %q", i+1, got, want)
				}
			}

			code, stdout, stderr = run(t, append([]string{"--format", "json"}, args...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("json: exit = %d, stderr = %q", code, stderr)
			}
			var rows []map[string]any
			if err := unmarshalKey([]byte(stdout), "items", &rows); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
			}
			var got []bool
			for _, r := range rows {
				b, ok := r["living"].(bool)
				if !ok {
					t.Fatalf("row %v has no boolean living", r)
				}
				got = append(got, b)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("living = %v, want %v", got, tt.want)
			}
		})
	}
}

// annDeathHunk is diff's text for the one change to a record that is not
// hidden, which --redact-living must still print.
const annDeathHunk = "changed\t@I1@\tINDI\n  in INDI > DEAT\n  - line 17: 2 DATE 9 OCT 1979\n  + line 17: 2 DATE 9 OCT 1978\n"

// redactLivingLeaks is the known gaps in --redact-living: for a TestRedactLiving
// row, the livingDetails its command still shows. The row fails once it shows
// none of them, so a gap cannot outlive its fix. Do not add a new command here.
var redactLivingLeaks = map[string][]string{}

// TestRedactLiving runs every command with --redact-living. Add each new
// command here: the test fails for a command with no row.
func TestRedactLiving(t *testing.T) {
	all := []string{"@I1@", "@I2@", "@I3@", "@I4@", "@I5@", "@F1@", "@F2@", "@N1@"}
	out := filepath.Join(t.TempDir(), "out.ged")
	sources := livingWithSources(t)
	tests := []struct {
		name string
		args []string
		code int
		keep []string // what must still be shown
	}{
		{"info", []string{"info", living}, ExitOK, []string{"INDI  5"}},
		{"get", append([]string{"get", living}, all...), ExitOK, []string{"0 @I3@ INDI", "1 NAME Living", "1 FAMS @F2@", "1 CHIL @I5@", "0 @N1@ NOTE Living", "Ann /Example/", "1 JUN 1925"}},
		{"get json", append([]string{"get", "--format", "json", living}, all...), ExitOK, []string{`"@I3@"`, `"Living"`, "Ann /Example/"}},
		{"list indi", []string{"list", living, "indi"}, ExitOK, []string{"@I3@\tLiving\t\t\ttrue", "Ann /Example/"}},
		{"list fam", []string{"list", living, "fam"}, ExitOK, []string{"@F2@\t@I4@\t@I3@\t\t1", "1 JUN 1925"}},
		{"list json", []string{"list", "--format", "json", living, "indi"}, ExitOK, []string{`"name": "Living"`, "Ann /Example/"}},
		{"list names", []string{"list", living, "names"}, ExitOK, []string{"@I3@\t1\tLiving\t\t\t\t\t\t0\t\n", "@I1@\t1\tAnn /Example/\t"}},
		{"list names json", []string{"list", "--format", "json", living, "names"}, ExitOK, []string{`"value": "Living"`, "Ann /Example/"}},
		{"list names repeated", []string{"list", "--repeated", living, "names"}, ExitOK, nil},
		{"list plac", []string{"list", living, "plac"}, ExitOK, []string{"2\tOldtown, Example County\n"}},
		{"list plac json", []string{"list", "--format", "json", living, "plac"}, ExitOK, []string{`"place": "Oldtown, Example County"`, `"count": 2`}},
		// Only Ann's and Bob's lines, and the family of theirs, are counted.
		{"list tags", []string{"list", living, "tags"}, ExitOK, []string{"2\tINDI.NAME\n", "1\tFAM.MARR.PLAC\n"}},
		{"list values", []string{"list", "--format", "json", living, "values", "INDI.BIRT.PLAC"}, ExitOK, []string{`"value": "Oldtown, Example County"`, `"count": 1`}},
		// Cleo's (@I3@) birthplace is hidden; Ann's shows.
		{"list with", []string{"list", "--with", "INDI.BIRT.PLAC", "--with", "INDI.RESI.ADDR", living, "indi"}, ExitOK, []string{"@I3@\tLiving\t\t\ttrue\t\t\n", "\tOldtown, Example County\t"}},
		{"list with json", []string{"list", "--format", "json", "--with", "INDI.BIRT.PLAC", living, "indi"}, ExitOK, []string{`"INDI.BIRT.PLAC": []`, `"Oldtown, Example County"`}},
		{"list note", []string{"list", living, "note"}, ExitOK, []string{"@N1@\tLiving\n"}},
		{"list note json", []string{"list", "--format", "json", living, "note"}, ExitOK, []string{`"xref": "@N1@"`, `"text": "Living"`}},
		{"extract", []string{"extract", living, "I1", "I3", "I5", "-o", "-"}, ExitOK, []string{"0 @I3@ INDI", "1 NAME Living", "1 CHIL @I5@", "Ann /Example/", "1 JUN 1925"}},
		{"extract json", []string{"extract", "--format", "json", living, "I3", "-o", "-"}, ExitOK, []string{"0 @I3@ INDI", "1 NAME Living"}},
		{"validate", []string{"validate", "--min-severity", "info", living}, ExitFound, []string{"INVALID_LEVEL\tLiving", "@I5@ line 46\tINVALID_DATE\tLiving"}},
		{"merge people", []string{"merge", "people", living, "@I3@", "@I5@", "-o", out}, ExitOK, []string{"conflict\tBIRT\tLiving", "repointed\t@F2@\tFAM.CHIL"}},
		{"merge people json", []string{"merge", "people", "--format", "json", living, "@I1@", "@I3@", "-o", out}, ExitOK, []string{"\"lines\": [\n            \"Living\""}},
		// Each pair is redacted by its own records: Bob's lines show, Cleo's
		// do not.
		{"merge people several", []string{"merge", "people", living, "@I1@", "@I2@", "@I3@", "-o", out}, ExitOK, []string{"@I1@\t@I2@\tconflict\tNAME\t1 NAME Bob /Example/", "@I1@\t@I3@\tconflict\tBIRT\tLiving"}},
		{"merge families", []string{"merge", "families", living, "@F1@", "@F2@", "-o", out}, ExitOK, []string{"conflict\tMARR\tLiving", "repointed\t@I5@\tINDI.FAMC"}},
		// Source and repository records are not redacted; what the report
		// says of the living people citing them is their xrefs.
		{"merge sources", []string{"merge", "sources", sources, "@S1@", "@S2@", "-o", out}, ExitOK, []string{"repointed\t@I3@\tINDI.BIRT.SOUR", "1 TITL Example register"}},
		{"merge repositories", []string{"merge", "repositories", sources, "@R1@", "@R2@", "-o", out}, ExitOK, []string{"repointed\t@S2@\tSOUR.REPO"}},
		// Multimedia records are not redacted either.
		{"merge media", []string{"merge", "media", livingWithMedia(t, "1 OBJE @O2@\n"), "@O1@", "@O2@", "-o", out}, ExitOK, []string{"repointed\t@I3@\tINDI.OBJE", "moved\tNOTE\t1 NOTE Family album"}},
		// A title under Cleo's collapsed link is hers, so it is hidden.
		{"merge media collapsed", []string{"merge", "media", livingWithMedia(t, "1 OBJE @O1@\n2 TITL Cleo in Hiddenvale\n1 OBJE @O2@\n2 TITL Cleo at Secret Lane\n"), "@O1@", "@O2@", "-o", out}, ExitOK, []string{"collapsed\t@I3@\tINDI.OBJE", "dropped\tTITL\tLiving\tLiving", "moved\tNOTE\t1 NOTE Family album"}},
		// living-changed.ged changes Ann's (@I1@) death date and Cleo's (@I3@)
		// birthplace; living-died.ged also gives Cleo a death, so she is living
		// in one file only and must still be hidden whichever side that is.
		{"diff", []string{"diff", living, "testdata/living-changed.ged"}, ExitOK, []string{"changed\t@I3@\tINDI\n  Living\n", annDeathHunk}},
		{"diff json", []string{"diff", "--format", "json", living, "testdata/living-changed.ged"}, ExitOK, []string{`"redacted": true`, `"redacted": false`, "9 OCT 1978"}},
		{"diff living in old only", []string{"diff", living, "testdata/living-died.ged"}, ExitOK, []string{"changed\t@I3@\tINDI\n  Living\n", annDeathHunk}},
		{"diff living in new only", []string{"diff", "testdata/living-died.ged", living}, ExitOK, []string{"changed\t@I3@\tINDI\n  Living\n", "  in INDI > DEAT\n  - line 17: 2 DATE 9 OCT 1978\n"}},
		// Cleo's (@I3@) style finding is hidden; Ann's (@I1@) is not.
		{"validate style", []string{"validate", "--style", "NAME_VENDOR_TAG", livingWithStyle(t)}, ExitFound, []string{"@I1@ line 11\tNAME_VENDOR_TAG\tName style:", "@I3@ line 27\tNAME_VENDOR_TAG\tLiving\t"}},
		{"validate style json", []string{"validate", "--format", "json", "--style", "NAME_VENDOR_TAG", livingWithStyle(t)}, ExitFound, []string{"\"code\": \"NAME_VENDOR_TAG\",\n      \"message\": \"Living\""}},
		{"validate json", []string{"validate", "--format", "json", "--min-severity", "info", living}, ExitFound, []string{`"code": "INVALID_DATE"`, `"message": "Living"`}},
		// TestCombineRedactLiving checks the file written.
		{"combine", []string{"combine", "--strategy", "zip", living, living, "-o", filepath.Join(t.TempDir(), "out.ged")}, ExitOK, []string{"5 individuals"}},
		{"ancestors", []string{"ancestors", living, "@I5@"}, ExitOK, []string{"1\t@I3@\tLiving\t\t\ttrue", "Ann /Example/"}},
		{"ancestors ahnentafel", []string{"ancestors", "--number", "ahnentafel", living, "@I5@"}, ExitOK, []string{"3\t1\t@I3@\tLiving\t\t\ttrue\t\n", "Ann /Example/"}},
		{"descendants", []string{"descendants", living, "@I1@"}, ExitOK, []string{"1\t@I3@\tLiving", "2\t@I5@\tLiving"}},
		{"descendants register", []string{"descendants", "--number", "register", living, "@I1@"}, ExitOK, []string{"2\t+\ti\t1\t@F1@\t1\t@I3@\tLiving\t\t\ttrue\t\n", "\t@I5@\tLiving\t\t\ttrue\t\n"}},
		{"chart tree", []string{"chart", "tree", living, "--home", "@I3@"}, ExitOK, []string{`"@I3@" [label="Living", fillcolor=`, `"@I5@" [label="Living", fillcolor=`, "Ann /Example/"}},
		{"chart pedigree", []string{"chart", "pedigree", living, "@I5@"}, ExitOK, []string{"<title>@I3@</title>", `font-weight="bold">Living</text>`, "Ann /Example/", "m. 1 JUN 1925, Oldtown, Example County"}},
		{"chart fan", []string{"chart", "fan", living, "@I5@"}, ExitOK, []string{"<title>@I3@</title>", `font-weight="bold">Living</text>`, "Ann /Example/"}},
		{"chart fan json", []string{"chart", "fan", "--format", "json", living, "@I5@"}, ExitOK, []string{`"name": "Living"`, "Ann /Example/"}},
		{"chart pedigree json", []string{"chart", "pedigree", "--format", "json", living, "@I5@"}, ExitOK, []string{`"name": "Living"`, "Ann /Example/"}},
		{"chart tree json", []string{"chart", "tree", "--format", "json", living, "--home", "@I3@"}, ExitOK, []string{`"name": "Living"`, "Ann /Example/"}},
		{"chart descendants", []string{"chart", "descendants", living, "@I1@"}, ExitOK, []string{"<title>@I3@</title>", `font-weight="bold">Living</text>`, "Ann /Example/"}},
		{"chart descendants json", []string{"chart", "descendants", "--format", "json", living, "@I1@"}, ExitOK, []string{`"name": "Living"`, "Ann /Example/"}},
		{"relatives", []string{"relatives", living, "@I3@"}, ExitOK, []string{"self\t\t@I3@\tLiving", "child\t@F2@\t@I5@\tLiving", "Bob /Example/"}},
		{"duplicates", []string{"duplicates", living, living}, ExitOK, []string{"@I3@\tLiving\t\t\ttrue", "Ann /Example/"}},
		// refs prints xrefs and tag paths only, the same with or without it.
		{"refs", []string{"refs", living, "@I3@", "@I5@"}, ExitOK, []string{"@F1@\tFAM.CHIL\t@I3@\n", "@F2@\tFAM.WIFE\t@I3@\n", "@F2@\tFAM.CHIL\t@I5@\n"}},
		{"edit-name", []string{"edit-name", living, "@I3@", "1", "--type", "birth", "-o", out}, ExitOK, []string{"@I3@ name 1", "before\tLiving\n  after\tLiving\n"}},
		{"edit-name json", []string{"edit-name", "--format", "json", living, "@I1@", "1", "--type", "birth", "-o", out}, ExitOK, []string{`"2 TYPE birth"`, "Ann /Example/"}},
		// retag reports counts; a finding the edit adds about Cleo is hidden.
		{"retag", []string{"retag", living, "INDI.RESI", "PROP", "-o", out}, ExitOK, []string{"1 line INDI.RESI renamed PROP"}},
		{"retag findings", []string{"retag", living, "INDI.RESI.ADDR", "HUSB", "-o", out}, ExitFound, []string{"UNEXPECTED_SUBSTRUCTURE\tLiving"}},
		// strip reports counts; a finding the edit adds about Cleo is hidden.
		{"strip", []string{"strip", living, "INDI.SEX", "-o", out}, ExitOK, []string{"5 lines INDI.SEX removed"}},
		{"strip findings", []string{"strip", living, "INDI.NAME", "@I3@", "-o", out}, ExitFound, []string{"MISSING_NAME\tLiving"}},
		// hoist reports xrefs and counts; a finding the edit adds about Cleo is hidden.
		{"hoist", []string{"hoist", living, "INDI.BIRT._NONE", "-o", out}, ExitOK, []string{"0 lines INDI.BIRT._NONE moved"}},
		{"hoist findings", []string{"hoist", living, "INDI.BIRT.DATE", "@I3@", "-o", out}, ExitFound, []string{"UNEXPECTED_SUBSTRUCTURE\tLiving"}},
		// move-value hides the value of a row that matched Cleo's address.
		{"move-value", []string{"move-value", living, livingMoves(t), "-o", out}, ExitOK, []string{"1 line moved", "row 2\tINDI.RESI.ADDR\tLiving\tto PLAC\t", "unmatched\trow 3\t*.PLAC\tNowhere"}},
		// Cleo's (@I3@) CHAN dates and note are hidden; Ann's (@I1@) are not.
		{"keep-latest-chan", []string{"keep-latest-chan", livingWithChans(t), "-o", out}, ExitOK, []string{"kept\t@I3@\tline 44\tLiving\n", "note\t@I3@\tline 41\tLiving\n", "kept\t@I1@\tline 21\t2 FEB 2002\n"}},
		// fold-publ reports source records, which are not redacted.
		{"fold-publ", []string{"fold-publ", livingWithPubl(t), "-o", out}, ExitOK, []string{"folded\t@S1@\tExample Press\tExample Press, 1901\n"}},
		// add-event hides the date and page of Cleo's (@I3@) burial, not Ann's (@I1@).
		{"add-event", []string{"add-event", sources, livingEvents(t), "-o", out}, ExitOK, []string{"added\t@I3@\tBURI\tLiving\t1 citation\trow 2\n", "added\t@I1@\tBURI\t1979\t1 citation\trow 3\n"}},
		{"add-event json", []string{"add-event", "--format", "json", sources, livingEvents(t), "-o", out}, ExitOK, []string{`"page": "Living"`, `"page": "Grave 12"`}},
		// Cleo's (@I3@) repeated birth is hidden; Ann's (@I1@) repeated death is not.
		{"repeated-events", []string{"repeated-events", livingWithRepeats(t)}, ExitOK, []string{"repeated\t@I3@\tBIRT\tLiving\tLiving\n", "repeated\t@I1@\tDEAT\t1 DEAT | 2 DATE 9 OCT 1979\t"}},
		{"repeated-events fold", []string{"repeated-events", "--fold", livingWithRepeats(t), "-o", out}, ExitOK, []string{"folded\t@I3@\tBIRT\tLiving\tLiving\n", "folded\t@I1@\tDEAT\t1 DEAT | 2 DATE 09 Oct 1979"}},
		// Cleo's (@I3@) repeated name is hidden; Ann's (@I1@) is not.
		{"repeated-names", []string{"repeated-names", livingWithRepeatedNames(t)}, ExitOK, []string{"repeated\t@I3@\tNAME\tLiving\tLiving\n", "repeated\t@I1@\tNAME\t1 NAME Ann /Example/\t1 NAME ann example\n"}},
		{"repeated-names fold", []string{"repeated-names", "--fold", livingWithRepeatedNames(t), "-o", out}, ExitOK, []string{"folded\t@I3@\tNAME\tLiving\tLiving\n", "folded\t@I1@\tNAME\t1 NAME ann example\t1 NAME Ann /Example/\n"}},
		// Cleo's (@I3@) folded birth is hidden; Ann's (@I1@) folded death is not.
		{"fold-event", []string{"fold-event", livingWithRepeats(t), "--batch", writeTemp(t, "folds.tsv", "@I3@\tBIRT\t1\t2\n@I1@\tDEAT\t1\t2\n"), "--note-prefix", "Also ", "-o", out}, ExitOK, []string{"row 1\tfolded\t@I3@\tBIRT\tLiving\tLiving\n", "row 1\tnoted\t@I3@\tBIRT\tLiving\tLiving\n", "row 2\tfolded\t@I1@\tDEAT\t1 DEAT | 2 DATE 09 Oct 1979\t"}},
		// Cleo's (@I3@) rewritten date is hidden; Ann's (@I1@) is not.
		{"rewrite-dates", []string{"rewrite-dates", "--format", "json", livingWithRepeats(t), "-o", out}, ExitOK, []string{`"rewritten": 2`, "\"before\": \"Living\",\n      \"after\": \"Living\"", "\"before\": \"09 Oct 1979\",\n      \"after\": \"09 OCT 1979\""}},
		// The decode finding is on Dirk's line, the note is Cleo's and the
		// validation issue is about Esme's birth date.
		{"convert", []string{"convert", living, "--to", "7.0", "-o", out}, ExitOK, []string{"5.5.1 -> 7.0", "INVALID_LEVEL\tline 40\tLiving", "Note @N1@\tLiving\tLiving\tLiving", "validation (1)\n  warning\t@I5@ line 46\tINVALID_DATE\tLiving\tvalidate\n", "VERSION_UPGRADE"}},
		{"convert json", []string{"convert", "--format", "json", living, "--to", "7.0", "-o", out}, ExitOK, []string{`"code": "INVALID_LEVEL"`, `"location": "Note @N1@"`, "\"code\": \"INVALID_DATE\",\n      \"message\": \"Living\""}},
	}
	covered := map[string]bool{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"--redact-living", "--reference-year", referenceYear}, tt.args...)
			code, stdout, stderr := run(t, args...)
			stdout, stderr = withoutTempDirs(stdout), withoutTempDirs(stderr)
			if code != tt.code {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, tt.code, stderr)
			}
			leaks, leaked := redactLivingLeaks[tt.name], false
			for _, detail := range livingDetails {
				if slices.Contains(leaks, detail) {
					leaked = leaked || strings.Contains(stdout, detail)
					continue
				}
				if strings.Contains(stdout, detail) || strings.Contains(stderr, detail) {
					t.Errorf("output shows %q:\n%s%s", detail, stdout, stderr)
				}
			}
			if leaks != nil && !leaked {
				t.Errorf("output no longer shows any of %q: drop %q from redactLivingLeaks", leaks, tt.name)
			}
			for _, want := range tt.keep {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, stdout)
				}
			}
		})
		cmd, _, err := newRootCmd().Find(tt.args)
		if err != nil {
			t.Fatal(err)
		}
		covered[cmd.CommandPath()] = true
	}
	for _, cmd := range allCommands(newRootCmd()) {
		if !cmd.HasSubCommands() && !covered[cmd.CommandPath()] && !slices.Contains(withoutRedaction, commandName(cmd)) {
			t.Errorf("command %q has no row in TestRedactLiving, and is not in withoutRedaction", cmd.CommandPath())
		}
	}
}

// TestRedactLivingRejected runs each command in withoutRedaction with
// --redact-living, which it rejects, and without, which it runs.
func TestRedactLivingRejected(t *testing.T) {
	esme := writeTemp(t, "esme.ged", "0 @I5@ INDI\n1 NAME Esme /Changed/\n1 SEX F\n1 FAMC @F2@\n")
	header := writeTemp(t, "head.ged", "0 HEAD\n1 SOUR gedcom-cli-test\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n")
	tests := map[string][]string{
		"put":          {"put", living, esme},
		"put-header":   {"put-header", living, header},
		"delete":       {"delete", "--force", living, "@I5@"},
		"media check":  {"media", "check", "--root", "testdata", living},
		"media add":    {"media", "add", living, "@I3@", "photos/cleo.jpg"},
		"media set":    {"media", "set", living, "--batch", writeTemp(t, "files.tsv", "")},
		"media title":  {"media", "title", living, "--batch", writeTemp(t, "titles.tsv", "")},
		"places apply": {"places", "apply", living, livingPlaces(t)},
	}
	for _, name := range withoutRedaction {
		t.Run(name, func(t *testing.T) {
			args, ok := tests[name]
			if !ok {
				t.Fatalf("no row for %q", name)
			}
			out := filepath.Join(t.TempDir(), "out.ged")
			if name != "media check" {
				args = append(args, "-o", out)
			}
			for _, flagged := range [][]string{append([]string{"--redact-living"}, args...), append(slices.Clone(args), "--redact-living")} {
				code, stdout, stderr := run(t, flagged...)
				if want := "gedcom: " + name + " does not take --redact-living: it has nothing to redact\n"; code != ExitUsage || stdout != "" || stderr != want {
					t.Errorf("%q: exit = %d, stdout = %q, stderr = %q, want %d and %q", flagged, code, stdout, stderr, ExitUsage, want)
				}
				if _, err := os.Stat(out); err == nil {
					t.Errorf("%q wrote %s", flagged, out)
				}
			}
			if code, _, stderr := run(t, args...); code != ExitOK {
				t.Errorf("without --redact-living: exit = %d, stderr = %q", code, stderr)
			}
		})
	}
	if len(tests) != len(withoutRedaction) {
		t.Errorf("%d rows for %d commands in withoutRedaction", len(tests), len(withoutRedaction))
	}
}

// TestConvertRedactLivingRenamedXRef checks that convert hides what its report
// says about a living person whose xref conversion to 7.0 renames, also when
// --fail-on-loss stops the conversion, and keeps the note that maps the xref.
func TestConvertRedactLivingRenamedXRef(t *testing.T) {
	in := writeTemp(t, "in.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @esme@ INDI\n1 NAME Esme /Example/\n1 BIRT\n2 DATE 10 FEB 1980/81\n"+
		"1 RESI\n2 DATE @#DJULIAN@ 5 MAR 1985\n0 TRLR\n")
	for _, tc := range []struct {
		name string
		flag []string
		code int
	}{
		{"written", nil, ExitOK},
		{"fail on loss", []string{"--fail-on-loss"}, ExitFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			args := append([]string{"--redact-living", "--reference-year", referenceYear, "convert"}, tc.flag...)
			code, stdout, stderr := run(t, append(args, in, "--to", "7.0", "-o", out)...)
			stdout, stderr = withoutTempDirs(stdout), withoutTempDirs(stderr)
			if code != tc.code {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, tc.code, stderr)
			}
			if !strings.Contains(stdout, "Individual @esme@\t@esme@\t@ESME@\t") {
				t.Errorf("stdout lacks the xref rename:\n%s", stdout)
			}
			if !strings.Contains(stdout, "Individual @ESME@ > BIRT > DATE\tLiving\tLiving\tLiving\n") {
				t.Errorf("stdout lacks the redacted date note:\n%s", stdout)
			}
			for _, detail := range []string{"Esme", "1980", "1985", "JULIAN"} {
				if strings.Contains(stdout, detail) {
					t.Errorf("output shows %q:\n%s", detail, stdout)
				}
			}
		})
	}
}

// livingWithSources is the living fixture with two copies of one source
// (@S1@, @S2@) and of one repository (@R1@, @R2@), the second of each named
// from Cleo's birth and the second source, for the merge sources and
// merge repositories rows.
func livingWithSources(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "2 PLAC Hiddenvale, Example County\n", "2 PLAC Hiddenvale, Example County\n2 SOUR @S2@\n", 1)
	s = strings.Replace(s, "0 TRLR\n", "0 @S1@ SOUR\n1 TITL Example register\n1 REPO @R1@\n"+
		"0 @S2@ SOUR\n1 TITL Example register\n1 REPO @R2@\n"+
		"0 @R1@ REPO\n1 NAME Example Archive\n0 @R2@ REPO\n1 NAME Example Archive\n0 TRLR\n", 1)
	return writeTemp(t, "living-sources.ged", s)
}

// livingWithPubl is livingWithSources with a DATE under @S1@'s PUBL, for
// the fold-publ rows.
func livingWithPubl(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(livingWithSources(t))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "1 TITL Example register\n1 REPO @R1@\n", "1 TITL Example register\n1 PUBL Example Press\n2 DATE 1901\n1 REPO @R1@\n", 1)
	return writeTemp(t, "living-publ.ged", s)
}

// livingWithChans is the living fixture with two CHAN lines on Ann (@I1@)
// and on Cleo (@I3@), Cleo's first with a NOTE, for the keep-latest-chan
// rows.
func livingWithChans(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "1 FAMS @F1@\n0 @I2@", "1 FAMS @F1@\n1 CHAN\n2 DATE 1 JAN 2001\n1 CHAN\n2 DATE 2 FEB 2002\n0 @I2@", 1)
	s = strings.Replace(s, "1 FAMS @F2@\n0 @I4@", "1 FAMS @F2@\n1 CHAN\n2 DATE 3 MAR 2003\n2 NOTE Moved to Hiddenvale\n1 CHAN\n2 DATE 4 APR 2004\n0 @I4@", 1)
	return writeTemp(t, "living-chan.ged", s)
}

// livingWithMedia is the living fixture with two copies of one photo (@O1@,
// @O2@), linked from Cleo by links, for the merge media rows.
func livingWithMedia(t *testing.T, links string) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "1 RESI\n2 ADDR 12 Secret Lane\n", "1 RESI\n2 ADDR 12 Secret Lane\n"+links, 1)
	s = strings.Replace(s, "0 TRLR\n", "0 @O1@ OBJE\n1 FILE photos/family.jpg\n2 FORM jpg\n"+
		"0 @O2@ OBJE\n1 FILE photos/family.jpg\n2 FORM jpg\n1 NOTE Family album\n0 TRLR\n", 1)
	return writeTemp(t, "living-media.ged", s)
}

// livingWithRepeats is the living fixture with Cleo's birth and Ann's death
// each written a second time, for the repeated-events rows.
func livingWithRepeats(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "2 PLAC Hiddenvale, Example County\n", "2 PLAC Hiddenvale, Example County\n1 BIRT\n2 DATE 15 Aug 1950\n2 NOTE Born at home\n", 1)
	s = strings.Replace(s, "2 DATE 9 OCT 1979\n", "2 DATE 9 OCT 1979\n1 DEAT\n2 DATE 09 Oct 1979\n", 1)
	return writeTemp(t, "living-repeats.ged", s)
}

// livingWithRepeatedNames is the living fixture with Ann's (@I1@) and
// Cleo's (@I3@) names each written a second time, for the repeated-names
// rows.
func livingWithRepeatedNames(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "1 NAME Ann /Example/\n", "1 NAME Ann /Example/\n1 NAME ann example\n", 1)
	s = strings.Replace(s, "1 NAME Cleo /Example/\n", "1 NAME Cleo /Example/\n1 NAME Cleo /Example/\n2 NOTE Also Cleo\n", 1)
	return writeTemp(t, "living-repeated-names.ged", s)
}

// livingWithStyle is the living fixture with a vendor tag under Ann's (@I1@)
// name and Cleo's (@I3@), for the NAME_VENDOR_TAG style check.
func livingWithStyle(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(living)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "1 NAME Ann /Example/\n", "1 NAME Ann /Example/\n2 _AKA Annie\n", 1)
	s = strings.Replace(s, "1 NAME Cleo /Example/\n", "1 NAME Cleo /Example/\n2 _AKA Clee\n", 1)
	return writeTemp(t, "living-style.ged", s)
}

// livingPlaces is a place table for the living fixture that renames Oldtown,
// Ann's and her family's place, and Hiddenvale, Cleo's.
func livingPlaces(t *testing.T) string {
	t.Helper()
	return writeTemp(t, "places.tsv", "place\tstandard\nOldtown, Example County\tOldtown\nHiddenvale, Example County\tHiddenvale\n")
}

// livingMoves is a move-value table for the living fixture that moves
// Cleo's address to her residence's PLAC, with a row that matches nothing.
func livingMoves(t *testing.T) string {
	t.Helper()
	return writeTemp(t, "moves.tsv", "path\tvalue\taction\nINDI.RESI.ADDR\t12 Secret Lane\tto PLAC\n*.PLAC\tNowhere\tto NOTE\n")
}

// livingEvents is an add-event table for livingWithSources that gives Cleo
// and Ann a burial, each cited to @S1@.
func livingEvents(t *testing.T) string {
	t.Helper()
	src := "xref\ttag\tdate\tsource\tpage\n@I3@\tBURI\t1990\t@S1@\tHiddenvale plot\n@I1@\tBURI\t1979\t@S1@\tGrave 12\n"
	return writeTemp(t, "events.tsv", src)
}

// TestRedactLivingWholeFiles checks the README's rule for the files written
// with --redact-living: extract and combine redact theirs (TestRedactLiving
// and TestCombineRedactLiving), and every other write command writes the
// whole tree unredacted.
func TestRedactLivingWholeFiles(t *testing.T) {
	sources := livingWithSources(t)
	for _, args := range [][]string{
		{"edit-name", living, "@I3@", "1", "--type", "birth"},
		{"retag", living, "INDI.RESI", "PROP"},
		{"strip", living, "INDI.SEX"},
		{"hoist", living, "INDI.SEX._NONE"},
		{"move-value", living, livingMoves(t)},
		{"fold-publ", livingWithPubl(t)},
		{"keep-latest-chan", livingWithChans(t)},
		{"add-event", livingWithSources(t), livingEvents(t)},
		{"rewrite-dates", livingWithRepeats(t)},
		{"merge", "people", living, "@I3@", "@I5@"},
		{"merge", "families", living, "@F1@", "@F2@"},
		{"merge", "sources", sources, "@S1@", "@S2@"},
		{"merge", "repositories", sources, "@R1@", "@R2@"},
		{"merge", "media", livingWithMedia(t, "1 OBJE @O2@\n"), "@O1@", "@O2@"},
		{"convert", living, "--to", "7.0"},
		{"repeated-events", "--fold", livingWithRepeats(t)},
		{"repeated-names", "--fold", livingWithRepeatedNames(t)},
		{"fold-event", livingWithRepeats(t), "@I3@", "BIRT", "--keep", "1", "--drop", "2", "--note-prefix", "Also "},
	} {
		t.Run(args[0], func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			args = append([]string{"--redact-living", "--reference-year", referenceYear}, append(args, "-o", out)...)
			if code, _, stderr := run(t, args...); code != ExitOK {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"Cleo /Example/", "Hiddenvale", "Secret Lane"} {
				if !strings.Contains(string(got), want) {
					t.Errorf("file written lacks %q:\n%s", want, got)
				}
			}
		})
	}
}

// TestLivingFixtureHasDetails checks that TestRedactLiving tests something:
// without --redact-living the fixture's details are shown.
func TestLivingFixtureHasDetails(t *testing.T) {
	_, got, _ := run(t, "get", living, "@I3@", "@I4@", "@I5@", "@F2@", "@N1@")
	_, findings, _ := run(t, "validate", living)
	for _, detail := range livingDetails {
		if !strings.Contains(got+findings, detail) {
			t.Errorf("unredacted output lacks %q", detail)
		}
	}
}

func TestLivingFlagErrors(t *testing.T) {
	for _, args := range [][]string{
		{"list", "--living-years", "0", living, "indi"},
		{"get", "--living-years", "-5", living, "@I1@"},
		{"validate", "--reference-year", "-1", living},
		{"info", "--redact-living=maybe", living},
	} {
		code, stdout, stderr := run(t, args...)
		if code != ExitUsage || stdout != "" || stderr == "" {
			t.Errorf("%v: exit = %d, stdout = %q, stderr = %q; want a usage error", args, code, stdout, stderr)
		}
	}
}

func TestLivingFlagsHelp(t *testing.T) {
	_, stdout, _ := run(t, "list", "--help")
	for _, want := range []string{"--redact-living", "--living-years int", "(default 110)", "--reference-year int", "0 means the current year"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, stdout)
		}
	}
}

func TestWithoutTempDirs(t *testing.T) {
	for in, want := range map[string]string{
		"wrote /tmp/TestCombineRedactLiving2219501234/001/share.ged: 3 records":       "wrote /tmp/TMP/share.ged: 3 records",
		"/var/T/TestConvertRedactLivingRenamedXReffail_on_loss3651619803/001/out.ged": "/var/T/TMP/out.ged",
		`"output": "C:\\Temp\\TestRedactLiving1980\\002\\out.ged"`:                    `"output": "C:\\Temp\\TMP\\out.ged"`,
		"1 BIRT\n2 DATE 1950\ntestdata/living.ged":                                    "1 BIRT\n2 DATE 1950\ntestdata/living.ged",
	} {
		if got := withoutTempDirs(in); got != want {
			t.Errorf("withoutTempDirs(%q) = %q, want %q", in, got, want)
		}
	}
}
