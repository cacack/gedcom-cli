package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cacack/gedcom-go/v3/gedcom"
)

// rewriteDatesGED is a 7.0 file with dates in the written form and out of
// it: lower-case months and keywords, leading zeros, values that are not
// dates, date phrases, and lower-case text on a _DATE, a PHRASE and a TIME.
const rewriteDatesGED = "testdata/rewrite-dates.ged"

// rewrittenDates is each DATE line of rewriteDatesGED the command rewrites,
// and what it becomes.
var rewrittenDates = [][2]string{
	{"2 DATE 07 Jun 1882\n", "2 DATE 7 JUN 1882\n"},
	{"2 DATE abt 1923\n", "2 DATE ABT 1923\n"},
	{"2 DATE from 1900 to 1910\n", "2 DATE FROM 1900 TO 1910\n"},
	{"2 DATE bet 01 jan 0096 and 0100\n", "2 DATE BET 1 JAN 96 AND 100\n"},
	// The spacing is not the command's to change.
	{"2 DATE JULIAN 5  mar  1700\n", "2 DATE JULIAN 5  MAR  1700\n"},
	{"2 DATE Cal 1905\n", "2 DATE CAL 1905\n"},
	{"2 DATE Est 1906\n", "2 DATE EST 1906\n"},
	{"2 DATE bef 03 Feb 1910\n", "2 DATE BEF 3 FEB 1910\n"},
	{"2 DATE Aft 1911\n", "2 DATE AFT 1911\n"},
	{"2 DATE to 1920\n", "2 DATE TO 1920\n"},
	// The phrase of an interpreted date is text, kept as written.
	{"2 DATE int 01 jan 1930 (new year's day)\n", "2 DATE INT 1 JAN 1930 (new year's day)\n"},
	{"2 DATE 09 dec 2020\n", "2 DATE 9 DEC 2020\n"},
	{"2 DATE 01 Sep 1920\n", "2 DATE 1 SEP 1920\n"},
}

// rewriteDatesSkipped is the text report's lines for the values of
// rewriteDatesGED that are left as written.
const rewriteDatesSkipped = "  skipped\t@I2@\tline 18\tnot a date\t7 June 1882\n" +
	"  skipped\t@I2@\tline 20\tnot a date\tabout 1923\n" +
	"  skipped\t@I2@\tline 40\tdate phrase\t(after the harvest)\n"

// runRewriteDates runs rewrite-dates on in, returning the file written and
// the report, without the "wrote <out>: " that starts a text report.
func runRewriteDates(t *testing.T, in string, args ...string) (written, report string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, append(append([]string{"rewrite-dates"}, args...), in, "-o", out)...)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	return readFixture(t, out), strings.TrimPrefix(stdout, "wrote "+out+": ")
}

// TestRewriteDatesChangesOnlyTheDates checks the whole output against the
// input: the DATE lines out of the written form are rewritten, and every
// other line is as read, among them a value that is not a date, a date
// phrase, a _DATE, a PHRASE and a TIME with lower-case text.
func TestRewriteDatesChangesOnlyTheDates(t *testing.T) {
	input := readFixture(t, rewriteDatesGED)
	want := input
	for _, d := range rewrittenDates {
		want = replaceOnce(t, want, d[0], d[1])
	}
	for _, kept := range []string{
		"2 _DATE 07 jun 1905\n",
		"3 PHRASE late in the summer of 07 jun\n",
		"3 PHRASE the first of sep\n",
		"3 TIME 12:30:00z\n",
		"2 DATE 7 June 1882\n",
		"2 DATE about 1923\n",
		"2 DATE (after the harvest)\n",
	} {
		if !strings.Contains(want, kept) {
			t.Fatalf("expected output lacks %q", kept)
		}
	}

	written, report := runRewriteDates(t, rewriteDatesGED)
	if written != want {
		t.Errorf("written =\n%s\nwant\n%s", written, want)
	}
	if wantReport := "13 DATE rewritten, 3 skipped, 3 records changed\n" + rewriteDatesSkipped; report != wantReport {
		t.Errorf("report = %q, want %q", report, wantReport)
	}
	if got := readFixture(t, rewriteDatesGED); got != input {
		t.Error("the input file was changed")
	}
}

// TestRewriteDatesIssueExample checks that the three values out of the form
// in a small file are rewritten, and that only those three lines differ.
func TestRewriteDatesIssueExample(t *testing.T) {
	input := "0 HEAD\n1 GEDC\n2 VERS 7.0\n0 @I1@ INDI\n1 NAME Test /Person/\n1 BIRT\n2 DATE 07 Jun 1882\n1 DEAT\n2 DATE abt 1923\n1 RESI\n2 DATE from 1900 to 1910\n0 TRLR\n"
	written, report := runRewriteDates(t, writeTemp(t, "in.ged", input))
	in, out := strings.Split(input, "\n"), strings.Split(written, "\n")
	if len(in) != len(out) {
		t.Fatalf("written has %d lines, input %d", len(out), len(in))
	}
	var changed []string
	for i := range in {
		if in[i] != out[i] {
			changed = append(changed, out[i])
		}
	}
	want := []string{"2 DATE 7 JUN 1882", "2 DATE ABT 1923", "2 DATE FROM 1900 TO 1910"}
	if !reflect.DeepEqual(changed, want) {
		t.Errorf("changed lines = %q, want %q", changed, want)
	}
	if report != "3 DATE rewritten, 0 skipped, 1 record changed\n" {
		t.Errorf("report = %q", report)
	}
}

// TestRewriteDatesAlreadyWritten checks that a file in the written form
// comes back byte-identical with nothing rewritten, whatever its line
// endings: the file is the command's own output.
func TestRewriteDatesAlreadyWritten(t *testing.T) {
	first, _ := runRewriteDates(t, rewriteDatesGED)
	for name, content := range map[string]string{
		"lf":           first,
		"crlf and bom": "\ufeff" + strings.ReplaceAll(first, "\n", "\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			again, report := runRewriteDates(t, writeTemp(t, "in.ged", content))
			if again != content {
				t.Errorf("written =\n%q\nwant\n%q", again, content)
			}
			if want := "0 DATE rewritten, 3 skipped, 0 records changed\n" + rewriteDatesSkipped; report != want {
				t.Errorf("report = %q, want %q", report, want)
			}
		})
	}
}

// TestRewriteDatesKeepsLineEndings checks that a rewritten line keeps the
// file's CRLF, and the file its BOM.
func TestRewriteDatesKeepsLineEndings(t *testing.T) {
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	input := "\ufeff" + crlf(readFixture(t, rewriteDatesGED))
	want := input
	for _, d := range rewrittenDates {
		want = replaceOnce(t, want, crlf(d[0]), crlf(d[1]))
	}
	if written, _ := runRewriteDates(t, writeTemp(t, "in.ged", input)); written != want {
		t.Errorf("written =\n%q\nwant\n%q", written, want)
	}
}

// TestRewriteDatesJSON checks the JSON report, and that every value the
// command rewrote in the fixture parses to the date it parsed to before.
func TestRewriteDatesJSON(t *testing.T) {
	_, stdout := runRewriteDates(t, rewriteDatesGED, "--format", "json")
	var report rewriteDatesReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if report.Input != rewriteDatesGED || report.Rewritten != len(rewrittenDates) || report.RecordsChanged != 3 || len(report.Dates) != len(rewrittenDates) {
		t.Fatalf("report = %+v", report)
	}
	if first := (rewrittenDate{XRef: "@I1@", Line: 8, Old: "07 Jun 1882", New: "7 JUN 1882"}); report.Dates[0] != first {
		t.Errorf("dates[0] = %+v, want %+v", report.Dates[0], first)
	}
	wantSkipped := []skippedDate{
		{XRef: "@I2@", Line: 18, Value: "7 June 1882", Reason: "not a date"},
		{XRef: "@I2@", Line: 20, Value: "about 1923", Reason: "not a date"},
		{XRef: "@I2@", Line: 40, Value: "(after the harvest)", Reason: "date phrase"},
	}
	if !reflect.DeepEqual(report.Skipped, wantSkipped) {
		t.Errorf("skipped = %+v, want %+v", report.Skipped, wantSkipped)
	}
	// parsed is the date value parses to, without Original: the text as
	// written, the one field meant to differ.
	parsed := func(value string) *gedcom.Date {
		date, err := gedcom.ParseDate(value)
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		for d := date; d != nil; d = d.EndDate {
			d.Original = ""
		}
		return date
	}
	for i, d := range report.Dates {
		if want := strings.TrimSuffix(strings.TrimPrefix(rewrittenDates[i][1], "2 DATE "), "\n"); d.New != want {
			t.Errorf("dates[%d].new = %q, want %q", i, d.New, want)
		}
		if before, after := parsed(d.Old), parsed(d.New); !reflect.DeepEqual(before, after) {
			t.Errorf("%q parses to %+v, %q to %+v", d.Old, before, d.New, after)
		}
	}

	// Nothing to report is an empty list, not null.
	_, stdout = runRewriteDates(t, "testdata/minimal.ged", "--format", "json")
	if !strings.Contains(stdout, `"dates": []`) || !strings.Contains(stdout, `"skipped": []`) {
		t.Errorf("stdout = %s", stdout)
	}
}

// TestRewriteDates551 checks a 5.5.1 file: months and keywords are
// capitalized, and leading zeros, which 5.5.1 does not advise against and a
// year below 100 needs, stay.
func TestRewriteDates551(t *testing.T) {
	input := "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n0 @I1@ INDI\n1 NAME Test /Person/\n1 BIRT\n2 DATE 07 Jun 1882\n1 DEAT\n2 DATE @#DJULIAN@ abt 096\n1 BURI\n2 DATE 01 JAN 1924\n0 TRLR\n"
	want := strings.NewReplacer("07 Jun 1882", "07 JUN 1882", "@#DJULIAN@ abt 096", "@#DJULIAN@ ABT 096").Replace(input)
	written, report := runRewriteDates(t, writeTemp(t, "in.ged", input))
	if written != want {
		t.Errorf("written =\n%s\nwant\n%s", written, want)
	}
	if report != "2 DATE rewritten, 0 skipped, 1 record changed\n" {
		t.Errorf("report = %q", report)
	}
}

// TestRewriteDatesContinued checks that a DATE continued on a CONC line is
// skipped: its first line alone is not the value.
func TestRewriteDatesContinued(t *testing.T) {
	input := "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n0 @I1@ INDI\n1 NAME Test /Person/\n1 BIRT\n2 DATE abt 18\n3 CONC 82\n0 TRLR\n"
	written, report := runRewriteDates(t, writeTemp(t, "in.ged", input))
	if written != input {
		t.Errorf("written =\n%s\nwant\n%s", written, input)
	}
	if want := "0 DATE rewritten, 1 skipped, 0 records changed\n  skipped\t@I1@\tline 9\tcontinued on CONC or CONT\tabt 18\n"; report != want {
		t.Errorf("report = %q, want %q", report, want)
	}
}

func TestRewriteDatesStdout(t *testing.T) {
	code, stdout, stderr := run(t, "rewrite-dates", rewriteDatesGED, "-o", "-")
	if code != ExitOK || !strings.Contains(stdout, "2 DATE 7 JUN 1882\n") || !strings.Contains(stderr, "wrote stdout: 13 DATE rewritten") {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestRewriteDatesUsage(t *testing.T) {
	if code, _, stderr := run(t, "rewrite-dates", rewriteDatesGED); code != ExitUsage || !strings.Contains(stderr, "--output") {
		t.Errorf("no -o: exit = %d, stderr = %q", code, stderr)
	}
	if code, _, _ := run(t, "rewrite-dates", rewriteDatesGED, "-o", rewriteDatesGED); code != ExitUsage {
		t.Errorf("-o the input: exit = %d, want %d", code, ExitUsage)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	if code, _, _ := run(t, "rewrite-dates", "-o", out); code != ExitUsage {
		t.Errorf("no file: exit = %d, want %d", code, ExitUsage)
	}
	if code, _, _ := run(t, "rewrite-dates", "testdata/no-such.ged", "-o", out); code != ExitError {
		t.Errorf("missing input: exit = %d, want %d", code, ExitError)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output written for a missing input: %v", err)
	}
}

// TestRewriteDatesHelp checks that the help says what is rewritten and what
// is not, and cites the specification.
func TestRewriteDatesHelp(t *testing.T) {
	_, stdout, _ := run(t, "rewrite-dates", "--help")
	for _, want := range []string{"7.0.18", "section 2.4", "section 2.2", "should be omitted", "5.5.1", "leading zeros", "_DATE", "PHRASE", "TIME"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
