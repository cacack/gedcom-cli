package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hoistGED is a 7.0 file with citations under three people's SEX: @I1@'s
// two, @I2@'s one with a PAGE, DATA, NOTE and vendor tag under it, and
// @I3@'s one, equal to a citation already at the record.
const hoistGED = "testdata/hoist.ged"

// runHoist runs hoist on hoistGED, returning the exit code, the file written
// ("" if none) and stdout.
func runHoist(t *testing.T, args ...string) (code int, written, stdout string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, _ = run(t, append(append([]string{"hoist", hoistGED}, args...), "-o", out)...)
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, string(got), stdout
}

// TestHoistChangesOnlyThePath checks the whole output against the input: the
// lines at the path move to the end of their record, a level up with the
// lines under them, one equal to a citation already there is dropped, and
// every other line is as read.
func TestHoistChangesOnlyThePath(t *testing.T) {
	input := readFixture(t, hoistGED)
	i1 := "1 SEX M\n2 SOUR @S1@\n3 PAGE p. 4\n2 SOUR @S2@\n"
	i1Hoisted := "1 SEX M\n1 SOUR @S1@\n2 PAGE p. 4\n1 SOUR @S2@\n"
	i2 := "2 SOUR @S1@\n3 PAGE p. 9\n3 DATA\n4 DATE 1 JAN 1900\n3 NOTE Read at the archive\n3 _APID 1,7602::1\n"
	i2Hoisted := "1 SOUR @S1@\n2 PAGE p. 9\n2 DATA\n3 DATE 1 JAN 1900\n2 NOTE Read at the archive\n2 _APID 1,7602::1\n"
	i2Birth := "1 BIRT\n2 DATE 1900\n"
	i3 := "1 SEX F\n2 SOUR @S2@\n"
	hoisted := func(i1Too, i2Too, i3Too bool) string {
		got := input
		if i1Too {
			got = replaceOnce(t, got, i1, i1Hoisted)
		}
		if i2Too {
			got = replaceOnce(t, got, i2, "")
			got = replaceOnce(t, got, i2Birth, i2Birth+i2Hoisted)
		}
		if i3Too {
			got = replaceOnce(t, got, i3, "1 SEX F\n")
		}
		return got
	}
	tests := []struct {
		name string
		args []string
		want string
		text string
	}{
		{"every person", []string{"INDI.SEX.SOUR"}, hoisted(true, true, true),
			"3 lines INDI.SEX.SOUR moved to the record, 1 dropped as repeats, 3 records changed\n" +
				"  @I1@\t2 moved\t0 dropped\n  @I2@\t1 moved\t0 dropped\n  @I3@\t0 moved\t1 dropped\n"},
		{"named records", []string{"INDI.SEX.SOUR", "--records", "@I1@,I3"}, hoisted(true, false, true),
			"2 lines INDI.SEX.SOUR moved to the record, 1 dropped as repeats, 2 records changed\n" +
				"  @I1@\t2 moved\t0 dropped\n  @I3@\t0 moved\t1 dropped\n"},
		{"no line at the path", []string{"INDI.SEX._NONE"}, input,
			"0 lines INDI.SEX._NONE moved to the record, 0 dropped as repeats, 0 records changed\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout := runHoist(t, tt.args...)
			if code != ExitOK {
				t.Fatalf("exit = %d, stdout = %q", code, stdout)
			}
			if got != tt.want {
				t.Errorf("output:\n%s\nwant:\n%s", got, tt.want)
			}
			if !strings.HasSuffix(stdout, tt.text) || !strings.HasPrefix(stdout, "wrote ") {
				t.Errorf("stdout = %q, want it to end %q", stdout, tt.text)
			}
		})
	}
}

// TestHoistAddedFindings checks that a move that adds a finding stops the
// write: a DATE is not permitted under an INDI.
func TestHoistAddedFindings(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "hoist", "--format", "json", hoistGED, "INDI.BIRT.DATE", "-o", out)
	if code != ExitError || !strings.Contains(stderr, "the edit adds 1 finding") {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a file was written (stat: %v)", err)
	}
	var report hoistReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if report.Written || report.Moved != 1 || report.Counts.Error != 1 || len(report.Findings) != 1 ||
		report.Findings[0].Code != "UNEXPECTED_SUBSTRUCTURE" || report.Findings[0].XRef != "@I2@" {
		t.Errorf("report = %+v", report)
	}
	code, _, stdout = runHoist(t, "INDI.BIRT.DATE")
	if code != ExitError || !strings.Contains(stdout, "not written: 1 line INDI.BIRT.DATE moved") {
		t.Errorf("text: exit = %d, stdout = %q", code, stdout)
	}
}

func TestHoistJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "hoist", "--format", "json", hoistGED, "INDI.SEX.SOUR", "--records", "I1,I3", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report hoistReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := []hoistChange{{"@I1@", 2, 0}, {"@I3@", 0, 1}}
	if !report.Written || report.Path != "INDI.SEX.SOUR" || len(report.Records) != 2 || report.Records[1] != "@I3@" ||
		report.Moved != 2 || report.Dropped != 1 || len(report.Changed) != 2 ||
		report.Changed[0] != want[0] || report.Changed[1] != want[1] || report.Findings == nil {
		t.Errorf("report = %+v", report)
	}
	// With no record named or changed, records and changed are empty arrays.
	_, stdout, _ = run(t, "hoist", "--format", "json", hoistGED, "INDI.SEX._NONE", "-o", out)
	if !strings.Contains(stdout, `"records": []`) || !strings.Contains(stdout, `"changed": []`) {
		t.Errorf("stdout = %s", stdout)
	}
}

// TestHoistStdout checks that -o - puts the GEDCOM on stdout and the report
// on stderr.
func TestHoistStdout(t *testing.T) {
	code, stdout, stderr := run(t, "hoist", hoistGED, "INDI.SEX.SOUR", "--records", "@I3@", "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "2 SOUR @S2@\n0 @S1@") || !strings.Contains(stdout, "1 SEX F\n0 @S1@ SOUR\n") ||
		!strings.HasPrefix(stderr, "wrote stdout: 0 lines INDI.SEX.SOUR moved to the record, 1 dropped") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}

// TestHoistRecordErrors checks that a named record the file lacks, or of
// another type than the path's, is an error and writes nothing.
func TestHoistRecordErrors(t *testing.T) {
	for _, tt := range []struct {
		records, want string
	}{
		{"@I1@,@I9@", "no such record: @I9@"},
		{"@S1@", "@S1@ is a record of type SOUR, not INDI"},
	} {
		out := filepath.Join(t.TempDir(), "out.ged")
		code, stdout, stderr := run(t, "hoist", hoistGED, "INDI.SEX.SOUR", "--records", tt.records, "-o", out)
		if code != ExitError || stdout != "" || !strings.Contains(stderr, tt.want) {
			t.Errorf("--records %s: exit = %d, stdout = %q, stderr = %q", tt.records, code, stdout, stderr)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("--records %s: a file was written (stat: %v)", tt.records, err)
		}
	}
}

func TestHoistUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{},                                 // no path
		{"INDI.SEX"},                       // a line at the record already
		{"INDI.SEX."},                      // empty tag in the path
		{"INDI.SEX.sour"},                  // not a tag
		{"INDI.NOTE.CONT"},                 // a continuation line
		{"INDI.SEX.SOUR", "INDI"},          // two paths
		{"INDI.SEX.SOUR", "--records", ""}, // no xref
	} {
		code, written, _ := runHoist(t, args...)
		if code != ExitUsage || written != "" {
			t.Errorf("hoist %q: exit = %d, want %d; written = %q", args, code, ExitUsage, written)
		}
	}
	if code, _, stderr := run(t, "hoist", hoistGED, "INDI.SEX.SOUR"); code != ExitUsage || !strings.Contains(stderr, "--output") {
		t.Errorf("no -o: exit = %d, stderr = %q", code, stderr)
	}
	if code, _, _ := run(t, "hoist", hoistGED, "INDI.SEX.SOUR", "-o", hoistGED); code != ExitUsage {
		t.Errorf("-o naming the input: exit = %d, want %d", code, ExitUsage)
	}
}
