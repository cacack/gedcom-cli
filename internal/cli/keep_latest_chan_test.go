package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// keepLatestChanGED is a 5.5.1 file with two CHAN lines on @I1@, the first
// with a NOTE; one on @I2@; three on @F1@, two on the same date told apart
// by TIME; two on @S1@ that tie; and two on @R1@, one of them unreadable.
const keepLatestChanGED = "testdata/keep-latest-chan.ged"

// The fixture's repeated CHAN lines that keep-latest-chan removes.
const (
	chanI1Old = "1 CHAN\n2 DATE 12 APR 2007\n3 TIME 21:32:00\n2 NOTE Imported from the old tree\n"
	chanF1Old = "1 CHAN\n2 DATE 1 JAN 2011\n3 TIME 9:30:15.5\n1 CHAN\n2 DATE 5 MAY 2009\n"
)

// runKeepLatestChan runs keep-latest-chan on in, returning the exit code,
// the file written ("" if none), stdout and stderr.
func runKeepLatestChan(t *testing.T, in string, args ...string) (code int, written, stdout, stderr string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr = run(t, append(append([]string{"keep-latest-chan", in}, args...), "-o", out)...)
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, string(got), stdout, stderr
}

// TestKeepLatestChanChangesOnlyTheRepeats checks the whole output against
// the input: the CHAN lines removed go, with the lines under them, and every
// other line, those of a record skipped or with one CHAN included, is as
// read.
func TestKeepLatestChanChangesOnlyTheRepeats(t *testing.T) {
	input := readFixture(t, keepLatestChanGED)
	without := func(blocks ...string) string {
		got := input
		for _, block := range blocks {
			got = replaceOnce(t, got, block, "")
		}
		return got
	}
	records := writeTemp(t, "records.txt", "# families\nF1\n\n")
	tests := []struct {
		name string
		args []string
		want string
		text string
	}{
		{"every record", nil, without(chanI1Old, chanF1Old),
			"3 CHAN removed from 2 records, 2 records skipped\n" +
				"  kept\t@I1@\tline 14\t8 DEC 2007 09:54:54\n" +
				"  removed\t@I1@\tline 10\t12 APR 2007 21:32:00\n" +
				"  note\t@I1@\tline 10\tImported from the old tree\n" +
				"  kept\t@F1@\tline 25\t1 JAN 2011 10:00\n" +
				"  removed\t@F1@\tline 28\t1 JAN 2011 9:30:15.5\n" +
				"  removed\t@F1@\tline 31\t5 MAY 2009\n" +
				"  skipped\t@S1@\tlines 35, 37\tCHAN lines tie for the latest\n" +
				"  skipped\t@R1@\tline 41\tCHAN not readable\n"},
		{"named records", []string{"--records", "@I1@,R1"}, without(chanI1Old), "1 CHAN removed from 1 record, 1 record skipped\n"},
		{"records from a file", []string{"--records-from", records}, without(chanF1Old), "2 CHAN removed from 1 record\n"},
		{"one CHAN", []string{"--records", "@I2@"}, input, "0 CHAN removed from 0 records\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout, stderr := runKeepLatestChan(t, keepLatestChanGED, tt.args...)
			if code != ExitOK {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if got != tt.want {
				t.Errorf("output:\n%s\nwant:\n%s", got, tt.want)
			}
			if !strings.HasPrefix(stdout, "wrote ") || !strings.Contains(stdout, ": "+tt.text) {
				t.Errorf("stdout = %q, want it to hold %q", stdout, tt.text)
			}
		})
	}
}

// TestKeepLatestChanIssueExample checks the example of a vendor export: the
// 8 DEC 2007 CHAN is kept, and validate no longer reports CHAN.
func TestKeepLatestChanIssueExample(t *testing.T) {
	const head = "0 HEAD\n1 SOUR gedcom-cli-test\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n0 @I1@ INDI\n1 NAME John /Example/\n"
	const older = "1 CHAN\n2 DATE 12 APR 2007\n3 TIME 21:32:00\n"
	const latest = "1 CHAN\n2 DATE 8 DEC 2007\n3 TIME 09:54:54\n"
	in := writeTemp(t, "in.ged", head+older+latest+"0 TRLR\n")
	if _, stdout, _ := run(t, "validate", in); !strings.Contains(stdout, "CARDINALITY_EXCEEDED\tCHAN") {
		t.Fatalf("the example's finding is not the CHAN one:\n%s", stdout)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	if code, _, stderr := run(t, "keep-latest-chan", in, "-o", out); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := head + latest + "0 TRLR\n"; string(got) != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if _, stdout, _ := run(t, "validate", out); strings.Contains(stdout, "CARDINALITY_EXCEEDED") {
		t.Errorf("validate still reports:\n%s", stdout)
	}
}

// TestKeepLatestChanSkipped checks that a record whose CHAN lines cannot be
// read, or tie, is reported and left as read.
func TestKeepLatestChanSkipped(t *testing.T) {
	tests := []struct {
		name  string
		chans string
		want  string
	}{
		{"no DATE", "1 CHAN\n1 CHAN\n2 DATE 1 JAN 2000\n", "line 8\tCHAN not readable"},
		{"not an exact date", "1 CHAN\n2 DATE ABT 2000\n1 CHAN\n2 DATE 1 JAN 2000\n", "line 8\tCHAN not readable"},
		{"not a time", "1 CHAN\n2 DATE 1 JAN 2000\n3 TIME noon\n1 CHAN\n2 DATE 1 JAN 1999\n", "line 8\tCHAN not readable"},
		{"same date and time", "1 CHAN\n2 DATE 1 JAN 2000\n3 TIME 10:00\n1 CHAN\n2 DATE 1 JAN 2000\n3 TIME 10:00:00\n", "lines 8, 11\tCHAN lines tie"},
		{"same date, one with no time", "1 CHAN\n2 DATE 1 JAN 2000\n1 CHAN\n2 DATE 1 JAN 2000\n3 TIME 10:00\n", "lines 8, 10\tCHAN lines tie"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "0 HEAD\n1 SOUR gedcom-cli-test\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n0 @N1@ NOTE Example\n" + tt.chans + "0 TRLR\n"
			code, got, stdout, stderr := runKeepLatestChan(t, writeTemp(t, "in.ged", input))
			if code != ExitOK {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if got != input {
				t.Errorf("output:\n%s\nwant:\n%s", got, input)
			}
			if !strings.Contains(stdout, ": 0 CHAN removed from 0 records, 1 record skipped\n  skipped\t@N1@\t"+tt.want) {
				t.Errorf("stdout = %q, want %q", stdout, tt.want)
			}
		})
	}
}

func TestKeepLatestChanJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "keep-latest-chan", "--format", "json", keepLatestChanGED, "--records", "I1,@S1@", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report keepLatestChanReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if !slices.Equal(report.Records, []string{"@I1@", "@S1@"}) || len(report.Changed) != 1 || len(report.Skipped) != 1 {
		t.Fatalf("report = %+v", report)
	}
	c := report.Changed[0]
	if c.XRef != "@I1@" || c.Kept.Line != 14 || c.Kept.Date != "8 DEC 2007" || c.Kept.Time != "09:54:54" ||
		len(c.Removed) != 1 || c.Removed[0].Line != 10 || len(c.Removed[0].Notes) != 1 || c.Removed[0].Notes[0] != "Imported from the old tree" {
		t.Errorf("changed = %+v", c)
	}
	if s := report.Skipped[0]; s.XRef != "@S1@" || s.Reason != chanTie || len(s.Lines) != 2 {
		t.Errorf("skipped = %+v", s)
	}
	// With no record named, records is an empty array.
	_, stdout, _ = run(t, "keep-latest-chan", "--format", "json", keepLatestChanGED, "-o", out)
	if !strings.Contains(stdout, `"records": []`) {
		t.Errorf("stdout = %s", stdout)
	}
}

// TestKeepLatestChanNotes checks that a removed CHAN's NOTE and 7.0 SNOTE
// are reported, a pointer by its xref, and the kept CHAN's NOTE is not.
func TestKeepLatestChanNotes(t *testing.T) {
	input := "0 HEAD\n1 GEDC\n2 VERS 7.0\n0 @N1@ SNOTE Shared\n0 @I1@ INDI\n" +
		"1 CHAN\n2 DATE 1 JAN 2000\n2 SNOTE @N1@\n2 NOTE Merged\n" +
		"1 CHAN\n2 DATE 2 JAN 2000\n2 NOTE Current\n0 TRLR\n"
	in := writeTemp(t, "in.ged", input)
	code, got, stdout, stderr := runKeepLatestChan(t, in)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := replaceOnce(t, input, "1 CHAN\n2 DATE 1 JAN 2000\n2 SNOTE @N1@\n2 NOTE Merged\n", ""); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if want := "  note\t@I1@\tline 6\t@N1@\n  note\t@I1@\tline 6\tMerged\n"; !strings.Contains(stdout, want) || strings.Contains(stdout, "Current") {
		t.Errorf("stdout = %q, want it to hold %q and not the kept note", stdout, want)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	_, stdout, _ = run(t, "keep-latest-chan", "--format", "json", in, "-o", out)
	var report keepLatestChanReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(report.Changed) != 1 || report.Changed[0].Kept.Notes != nil ||
		!slices.Equal(report.Changed[0].Removed[0].Notes, []string{"@N1@", "Merged"}) {
		t.Errorf("changed = %+v", report.Changed)
	}
}

func TestKeepLatestChanErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"unknown record", []string{"keep-latest-chan", keepLatestChanGED, "--records", "@I9@", "-o", out}, ExitError, "@I9@"},
		{"both record flags", []string{"keep-latest-chan", keepLatestChanGED, "--records", "@I1@", "--records-from", "x.txt", "-o", out}, ExitUsage, "not both"},
		{"no output", []string{"keep-latest-chan", keepLatestChanGED}, ExitUsage, "-o"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := run(t, tt.args...)
			if code != tt.code || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit = %d, stderr = %q; want %d and %q", code, stderr, tt.code, tt.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("a file was written (stat: %v)", err)
			}
		})
	}
}

// TestKeepLatestChanStdout checks that -o - puts the GEDCOM on stdout and
// the report on stderr.
func TestKeepLatestChanStdout(t *testing.T) {
	code, stdout, stderr := run(t, "keep-latest-chan", keepLatestChanGED, "--records", "@I1@", "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "12 APR 2007") || !strings.Contains(stdout, "8 DEC 2007") || !strings.HasPrefix(stderr, "wrote stdout: 1 CHAN removed") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}
