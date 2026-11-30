package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// foldPublGED is a 7.0 file with a source whose PUBL has a DATE and a PLAC
// (@S1@), one with a DATE only (@S2@), one with a PLAC only (@S3@), one
// with neither (@S4@) and one with no PUBL (@S5@).
const foldPublGED = "testdata/fold-publ.ged"

// The fixture's PUBL lines as read, and as fold-publ writes them.
const (
	publS1     = "1 PUBL Example Publishing, Inc\n2 DATE 2010\n2 PLAC Springfield, Example County, Ohio, USA\n"
	publS1Done = "1 PUBL Springfield, Example County, Ohio, USA: Example Publishing, Inc, 2010\n"
	publS2     = "1 PUBL Example Press\n2 DATE 1901\n"
	publS2Done = "1 PUBL Example Press, 1901\n"
	publS3     = "1 PUBL Example Directory Company\n2 PLAC Shelbyville, Example County, Ohio, USA\n"
	publS3Done = "1 PUBL Shelbyville, Example County, Ohio, USA: Example Directory Company\n"
)

// runFoldPubl runs fold-publ on in, returning the exit code, the file
// written ("" if none), stdout and stderr.
func runFoldPubl(t *testing.T, in string, args ...string) (code int, written, stdout, stderr string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr = run(t, append(append([]string{"fold-publ", in}, args...), "-o", out)...)
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, string(got), stdout, stderr
}

// TestFoldPublChangesOnlyThePubl checks the whole output against the input:
// each PUBL with a DATE or PLAC takes them into its value and loses the
// lines, and every other line, the PUBL with neither included, is as read.
func TestFoldPublChangesOnlyThePubl(t *testing.T) {
	input := readFixture(t, foldPublGED)
	fold := func(pairs ...string) string {
		got := input
		for i := 0; i < len(pairs); i += 2 {
			got = replaceOnce(t, got, pairs[i], pairs[i+1])
		}
		return got
	}
	records := writeTemp(t, "records.txt", "# sources\nS2\n\n@S4@\n")
	tests := []struct {
		name string
		args []string
		want string
		text string
	}{
		{"every source", nil, fold(publS1, publS1Done, publS2, publS2Done, publS3, publS3Done),
			"3 PUBL folded\n" +
				"  folded\t@S1@\tExample Publishing, Inc\tSpringfield, Example County, Ohio, USA: Example Publishing, Inc, 2010\n" +
				"  folded\t@S2@\tExample Press\tExample Press, 1901\n" +
				"  folded\t@S3@\tExample Directory Company\tShelbyville, Example County, Ohio, USA: Example Directory Company\n"},
		{"named records", []string{"--records", "@S1@,S3"}, fold(publS1, publS1Done, publS3, publS3Done), "2 PUBL folded\n"},
		{"records from a file", []string{"--records-from", records}, fold(publS2, publS2Done), "1 PUBL folded\n"},
		{"neither DATE nor PLAC, and no PUBL", []string{"--records", "@S4@,@S5@"}, input, "0 PUBL folded\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout, stderr := runFoldPubl(t, foldPublGED, tt.args...)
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

// TestFoldPublValidates checks that the output has none of the input's
// findings for a DATE or PLAC under a PUBL.
func TestFoldPublValidates(t *testing.T) {
	_, findings, _ := run(t, "validate", foldPublGED)
	if strings.Count(findings, "is not permitted under PUBL") != 4 {
		t.Fatalf("the fixture's findings are not the PUBL ones:\n%s", findings)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	if code, _, stderr := run(t, "fold-publ", foldPublGED, "-o", out); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if code, stdout, stderr := run(t, "validate", out); code != ExitOK || strings.Contains(stdout, "PUBL") {
		t.Errorf("validate: exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

// TestFoldPublRefused checks that a DATE or PLAC with lines under it, or a
// second one under the same PUBL, stops the write.
func TestFoldPublRefused(t *testing.T) {
	input := readFixture(t, foldPublGED)
	tests := []struct {
		name string
		with string // replaces publS1
		want string
	}{
		{"substructures", publS1 + "3 MAP\n4 LATI N39.9\n4 LONG W83.8\n", "  refused\t@S1@\tline 9\tPLAC\tline has MAP under it\n"},
		{"repeated", publS1 + "2 DATE 2011\n", "  refused\t@S1@\tline 10\tDATE\tPUBL has two DATE\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := writeTemp(t, "in.ged", replaceOnce(t, input, publS1, tt.with))
			code, got, stdout, stderr := runFoldPubl(t, in)
			if code != ExitError || got != "" || !strings.Contains(stderr, "1 line is refused") {
				t.Fatalf("exit = %d, written = %q, stderr = %q", code, got, stderr)
			}
			if !strings.Contains(stdout, "out.ged not written: 2 PUBL folded, 1 line refused\n") || strings.Contains(stdout, "folded\t@S1@") || !strings.HasSuffix(stdout, tt.want) {
				t.Errorf("stdout = %q, want it to end %q", stdout, tt.want)
			}
		})
	}
}

func TestFoldPublJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "fold-publ", "--format", "json", foldPublGED, "--records", "S2", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report foldPublReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := foldPublChange{XRef: "@S2@", Line: 13, Before: "Example Press", After: "Example Press, 1901"}
	if !report.Written || len(report.Records) != 1 || report.Records[0] != "@S2@" || len(report.Folded) != 1 ||
		report.Folded[0] != want || report.Refused == nil || report.Findings == nil {
		t.Errorf("report = %+v", report)
	}
	// With no record named, records is an empty array.
	_, stdout, _ = run(t, "fold-publ", "--format", "json", foldPublGED, "-o", out)
	if !strings.Contains(stdout, `"records": []`) {
		t.Errorf("stdout = %s", stdout)
	}
}

// TestFoldPublContinued checks that a value continued with CONC is folded
// whole and the PUBL written back split as 5.5.1 requires.
func TestFoldPublContinued(t *testing.T) {
	in := writeTemp(t, "in.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n"+
		"0 @S1@ SOUR\n1 TITL Example Register\n1 PUBL Example \n2 CONC Press\n2 PLAC Springfield, \n3 CONC Ohio\n0 TRLR\n")
	code, got, _, stderr := runFoldPubl(t, in)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(got, "1 TITL Example Register\n1 PUBL Springfield, Ohio: Example Press\n0 TRLR\n") {
		t.Errorf("output:\n%s", got)
	}
}

func TestFoldPublErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"not a source", []string{"fold-publ", foldPublGED, "--records", "@I1@", "-o", out}, ExitError, "@I1@ is a record of type INDI, not SOUR"},
		{"unknown record", []string{"fold-publ", foldPublGED, "--records", "@S9@", "-o", out}, ExitError, "@S9@"},
		{"both record flags", []string{"fold-publ", foldPublGED, "--records", "@S1@", "--records-from", "x.txt", "-o", out}, ExitUsage, "not both"},
		{"no output", []string{"fold-publ", foldPublGED}, ExitUsage, "-o"},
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

// TestFoldPublStdout checks that -o - puts the GEDCOM on stdout and the
// report on stderr.
func TestFoldPublStdout(t *testing.T) {
	code, stdout, stderr := run(t, "fold-publ", foldPublGED, "--records", "@S2@", "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, publS2Done) || !strings.HasPrefix(stderr, "wrote stdout: 1 PUBL folded") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}
