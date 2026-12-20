package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The golden files pin the surface the v1.0 promise covers: command and flag
// names, and every command's JSON keys and shapes. A change to either shows
// as a diff in them. Run with -update to rewrite them on purpose:
//
//	go test ./internal/cli -run 'TestSurfaceGolden|TestJSONGolden' -update
const goldenDir = "testdata/golden"

var updateGolden = flag.Bool("update", false, "rewrite the golden files from the current output")

// checkGolden compares got with the golden file at path, or with -update
// writes got to it.
func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run with -update to write it", err)
	}
	if want := string(b); got != want {
		t.Errorf("output differs from %s (run with -update if the change is meant):\n%s", path, lineDiff(want, got))
	}
}

// lineDiff lists the lines only in want ("-") and only in got ("+").
func lineDiff(want, got string) string {
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for _, l := range wantLines {
		if !slices.Contains(gotLines, l) {
			fmt.Fprintf(&b, "- %s\n", l)
		}
	}
	for _, l := range gotLines {
		if !slices.Contains(wantLines, l) {
			fmt.Fprintf(&b, "+ %s\n", l)
		}
	}
	if b.Len() == 0 {
		return "(the same lines, in another order)\n"
	}
	return b.String()
}

// TestSurfaceGolden pins every command, its arguments and its flags (name,
// shorthand, type, default), one line each so a diff names the command and
// the flag. Cobra's own help and completion commands, and the --help and
// --version flags, are included: they are part of what a user types.
func TestSurfaceGolden(t *testing.T) {
	root := newRootCmd()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	root.InitDefaultVersionFlag()
	var b strings.Builder
	for _, cmd := range append([]*cobra.Command{root}, allCommands(root)...) {
		cmd.InitDefaultHelpFlag()
		fmt.Fprintf(&b, "%s\tuse=%q\n", cmd.CommandPath(), cmd.Use)
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			fmt.Fprintf(&b, "%s --%s\tshorthand=%q\ttype=%s\tdefault=%q\n", cmd.CommandPath(), f.Name, f.Shorthand, f.Value.Type(), f.DefValue)
		})
	}
	checkGolden(t, filepath.Join(goldenDir, "surface.txt"), b.String())
}

// tempPathUnder matches a path under TMP in a JSON report, up to the end of
// its string: Windows' separators are backslashes, which JSON escapes as \\.
var tempPathUnder = regexp.MustCompile(`TMP(?:\\\\|/)(?:\\\\|[^"\\])*`)

// tempPaths writes each path under tmp in the JSON report s as TMP/..., with
// "/" for separators, so the golden files hold the same text on every
// system. tmp may be in s raw or, as on Windows, escaped.
func tempPaths(s, tmp string) string {
	s = replacePath(s, tmp, "TMP")
	return tempPathUnder.ReplaceAllStringFunc(s, func(path string) string {
		return strings.ReplaceAll(path, `\\`, "/")
	})
}

// TestTempPaths checks tempPaths on a report written on Windows and on one
// written elsewhere.
func TestTempPaths(t *testing.T) {
	const want = "{\n  \"output\": \"TMP/001/out.ged\",\n  \"message\": \"a \\\\ b\"\n}\n"
	tests := map[string]struct{ tmp, report string }{
		"windows": {`C:\Users\runner\AppData\Local\Temp\TestJSONGolden1`, "{\n  \"output\": \"C:\\\\Users\\\\runner\\\\AppData\\\\Local\\\\Temp\\\\TestJSONGolden1\\\\001\\\\out.ged\",\n  \"message\": \"a \\\\ b\"\n}\n"},
		"unix":    {"/tmp/TestJSONGolden1", "{\n  \"output\": \"/tmp/TestJSONGolden1/001/out.ged\",\n  \"message\": \"a \\\\ b\"\n}\n"},
	}
	for name, tt := range tests {
		if got := tempPaths(tt.report, tt.tmp); got != want {
			t.Errorf("%s: tempPaths =\n%s\nwant\n%s", name, got, want)
		}
	}
}

// writeReportKeys are the keys every write command's report has at its top
// level (writeReport, write.go).
var writeReportKeys = []string{"input", "output", "written", "stamped"}

// TestJSONGolden pins each command's --format json output over the synthetic
// fixtures. It fails for a command with no row, and for a write command with
// no row that writes (-o). Every report is an object, and a write's has the
// keys of writeReport.
func TestJSONGolden(t *testing.T) {
	dir := t.TempDir()
	// Every temporary path the output names is under tmp, written as TMP.
	tmp := filepath.Dir(dir)
	out := filepath.Join(dir, "out.ged")
	cropFile, cropRoot := cropFixture(t, cropGED("3 TOP 10\n3 LEFT 10\n3 HEIGHT 100\n3 WIDTH 100\n"), 50, 50)
	addFile, _ := mediaFixture(t, mediaGED)
	setFile, setRoot := mediaFixture(t, mediaSetGED, "photos/ada.jpg")
	titleFile, _ := mediaFixture(t, mediaTitle70GED)
	tests := map[string][]string{
		"info":               {"info", sample},
		"get":                {"get", records, "@I1@", "@F1@"},
		"refs":               {"refs", records, "U1", "S1"},
		"list":               {"list", records, "indi"},
		"ancestors":          {"ancestors", "--evidence", "--reference-year", referenceYear, evidenceFile, "@I1@"},
		"descendants":        {"descendants", "--reference-year", referenceYear, lineage, "@I8@"},
		"relatives":          {"relatives", families, "@I1@"},
		"chart tree":         {"chart", "tree", chartTree, "--home", "I5"},
		"chart pedigree":     {"chart", "pedigree", "--continuations", chartPedigreeCollapse, "I1"},
		"chart fan":          {"chart", "fan", "--generations", "3", chartPedigreeCollapse, "I1"},
		"chart descendants":  {"chart", "descendants", chartDescendantsCollapse, "I1"},
		"media check":        {"media", "check", "--root", cropRoot, cropFile},
		"media add":          {"media", "add", addFile, "F1", "photos/ada.jpg", "--form", "png", "-o", out},
		"media set":          {"media", "set", setFile, "--root", setRoot, "@O1@", "photos/ada.jpg", "-o", out},
		"media title":        {"media", "title", titleFile, "O1", "Example portrait", "-o", out},
		"places apply":       {"places", "apply", placesGED, placesTable, "-o", out},
		"merge people":       {"merge", "people", mergeFixture, "I1", "I2", "-o", out},
		"merge families":     {"merge", "families", mergeFixture, "F1", "F3", "-o", out},
		"merge sources":      {"merge", "sources", sourcesFixture, "S1", "S2", "-o", out},
		"merge repositories": {"merge", "repositories", sourcesFixture, "R1", "R3", "-o", out},
		"merge media":        {"merge", "media", mergeMediaFixture, "O1", "O3", "-o", out},
		"repeated-events":    {"repeated-events", repeatedGED, "@F1@"},
		"repeated-names":     {"repeated-names", repeatedNamesGED, "@I3@"},
		// A row whose name is not a command's runs a command another way.
		"repeated-events --fold": {"repeated-events", "--fold", repeatedGED, "@F1@", "-o", out},
		"repeated-names --fold":  {"repeated-names", "--fold", repeatedNamesGED, "@I1@", "-o", out},
		"fold-event":             {"fold-event", foldEventGED, "@I1@", "BIRT", "--keep", "2", "--drop", "1", "--note-prefix", "Also given as ", "-o", out},
		"fold-publ":              {"fold-publ", foldPublGED, "-o", out},
		"keep-latest-chan":       {"keep-latest-chan", keepLatestChanGED, "-o", out},
		"validate":               {"validate", "--min-severity", "info", problems},
		"duplicates":             {"duplicates", "--reference-year", referenceYear, duplicatesA, duplicatesB},
		"extract":                {"extract", extractFixture, "I1", "I5", "-o", out},
		"put":                    {"put", recordsFixture, writeFragment(t, "0 @I9@ INDI\n1 NAME Hal /Example/\n0 @I1@ INDI\n1 NAME Cora /Changed/\n"), "-o", out},
		"put-header":             {"put-header", headerFixture, writeFragment(t, ownHeader), "-o", out},
		"delete":                 {"delete", "--force", recordsFixture, "I2", "U1", "-o", out},
		"edit-name":              {"edit-name", names, "@I1@", "2", "--move-to", "1", "--clear-type", "-o", out},
		"retag":                  {"retag", retagGED, "INDI.BIRT.SOUR._APID", "EXID", "-o", out},
		"strip":                  {"strip", removeGED, "OBJE.FILE", "@O2@", "-o", out},
		"hoist":                  {"hoist", hoistGED, "INDI.BIRT.DATE", "-o", out},
		"move-value":             {"move-value", moveValueGED, writeTemp(t, "moves.tsv", "path\tvalue\taction\tprefix\nINDI.BIRT.ADDR\tExample General Hospital\tprepend PLAC\t\n*.PLAC\tat home\tto NOTE\tPlace given as: \n"), "-o", out},
		"add-event":              {"add-event", addEventGED, writeTemp(t, "events.tsv", addEventTable+"@F30@\tMARR\tJUN 1922\t@S4@\tLedger, rows 40 and 41\n@F12@\tMARR\t3 MAY 1901\t@S4@\tLedger, row 17\n"), "-o", out},
		"rewrite-dates":          {"rewrite-dates", rewriteDatesGED, "-o", out},
		"convert":                {"convert", lossy, "--to", "5.5.1", "-o", out},
		"diff":                   {"diff", diffOld, diffNew},
		"combine":                {"combine", "--strategy", "prefix", "--prefix", "C_", sample, combineFixture, "-o", out},
	}
	for _, cmd := range allCommands(newRootCmd()) {
		if cmd.HasSubCommands() {
			continue
		}
		name := strings.TrimPrefix(cmd.CommandPath(), "gedcom ")
		if _, ok := tests[name]; !ok {
			t.Errorf("command %q has no row: add one running it with --format json", name)
		}
		writes := false
		for row, args := range tests {
			if (row == name || strings.HasPrefix(row, name+" --")) && slices.Contains(args, "-o") {
				writes = true
			}
		}
		if isWriteCommand(cmd) && !writes {
			t.Errorf("write command %q has no row that writes: add one with -o", name)
		}
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"--format", "json"}, args...)...)
			if code != ExitOK && code != ExitFound {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			var report map[string]any
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatalf("stdout is not a JSON object: %v\n%s", err, stdout)
			}
			// An empty report pins no shape: give the row an input with results.
			if len(report) == 0 {
				t.Fatalf("stdout = %q, want a report with results; stderr = %q", stdout, stderr)
			}
			if slices.Contains(args, "-o") {
				for _, key := range writeReportKeys {
					if _, ok := report[key]; !ok {
						t.Errorf("write report has no %q", key)
					}
				}
			}
			got := tempPaths(stdout, tmp)
			file := strings.ReplaceAll(strings.ReplaceAll(name, " --", "-"), " ", "-")
			checkGolden(t, filepath.Join(goldenDir, "json", file+".json"), got)
		})
	}
}

// isWriteCommand reports whether cmd writes GEDCOM: it has the -o of
// addOutputFlag. A chart command's -o writes a graph and is not one.
func isWriteCommand(cmd *cobra.Command) bool {
	return cmd.Flags().Lookup("output") != nil && cmd.Parent().Name() != "chart"
}
