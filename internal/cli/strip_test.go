package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// removeGED is a 7.0 file with an importer's _OID on three media records,
// one with two of them and two with an _UPD under one, and an _OID on an
// individual.
const removeGED = "testdata/remove.ged"

// runRemove runs remove on removeGED, returning the exit code, the file
// written ("" if none) and stdout.
func runRemove(t *testing.T, args ...string) (code int, written, stdout string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, _ = run(t, append(append([]string{"strip", removeGED}, args...), "-o", out)...)
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, string(got), stdout
}

// TestRemoveChangesOnlyThePath checks the whole output against the input:
// the lines at the path go, with the lines under them, and every other line,
// a line with the same tag under another record type included, is as read.
func TestRemoveChangesOnlyThePath(t *testing.T) {
	input := readFixture(t, removeGED)
	o1 := "1 _OID 1001\n2 _UPD 2020-01-01\n1 _OID 1002\n"
	o2 := "1 _OID 2001\n"
	o3 := "1 _OID 3001\n2 _UPD 2021-02-02\n3 _BY uploader\n"
	cut := func(lines ...string) string {
		got := input
		for _, l := range lines {
			got = replaceOnce(t, got, l, "")
		}
		return got
	}
	tests := []struct {
		name string
		args []string
		want string
		text string
	}{
		{"every media record", []string{"OBJE._OID"}, cut(o1, o2, o3),
			"4 lines OBJE._OID removed, 3 lines under them, 3 records changed\n"},
		{"named records", []string{"OBJE._OID", "@O1@", "@O2@"}, cut(o1, o2),
			"3 lines OBJE._OID removed, 1 line under them, 2 records changed\n"},
		{"repeated --records without delimiters", []string{"OBJE._OID", "O3", "O3"}, cut(o3),
			"1 line OBJE._OID removed, 2 lines under them, 1 record changed\n"},
		{"deeper path", []string{"OBJE._OID._UPD"},
			cut("2 _UPD 2020-01-01\n", "2 _UPD 2021-02-02\n3 _BY uploader\n"),
			"2 lines OBJE._OID._UPD removed, 1 line under them, 2 records changed\n"},
		{"another record type", []string{"INDI._OID"}, cut("1 _OID 9001\n"),
			"1 line INDI._OID removed, 0 lines under them, 1 record changed\n"},
		{"no line at the path", []string{"OBJE._NONE"}, input,
			"0 lines OBJE._NONE removed, 0 lines under them, 0 records changed\n"},
		{"no line in the named records", []string{"OBJE._OID._UPD", "@O2@"}, input,
			"0 lines OBJE._OID._UPD removed, 0 lines under them, 0 records changed\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout := runRemove(t, tt.args...)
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

// TestRemoveLeavesUnreferenced checks that removing the last pointer to a
// record is written, though validate reports the record as unreferenced.
func TestRemoveLeavesUnreferenced(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.ged"), filepath.Join(dir, "out.ged")
	const cited = "0 HEAD\n1 GEDC\n2 VERS 7.0\n0 @I1@ INDI\n1 NAME Ada /Example/\n1 SOUR @S1@\n0 @S1@ SOUR\n1 TITL Register\n0 TRLR\n"
	if err := os.WriteFile(in, []byte(cited), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := run(t, "strip", in, "INDI.SOUR", "-o", out); code != ExitOK {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if got, want := readFixture(t, out), replaceOnce(t, cited, "1 SOUR @S1@\n", ""); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if _, stdout, _ := run(t, "validate", "--min-severity", "info", out); !strings.Contains(stdout, "UNREFERENCED_RECORD") {
		t.Errorf("validate does not report the unreferenced record: %q", stdout)
	}
}

// TestRemoveAddedFindings checks that a removal that adds a finding stops
// the write: a 7.0 media record requires a FILE.
func TestRemoveAddedFindings(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "strip", "--format", "json", removeGED, "OBJE.FILE", "@O2@", "-o", out)
	if code != ExitFound || !strings.Contains(stderr, "the edit adds 1 finding") {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a file was written (stat: %v)", err)
	}
	var report removeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if report.Written || report.Removed != 1 || report.Substructures != 1 || report.Counts.Error != 1 || len(report.Findings) != 1 ||
		report.Findings[0].Code != "MISSING_REQUIRED_SUBSTRUCTURE" || report.Findings[0].XRef != "@O2@" {
		t.Errorf("report = %+v", report)
	}
	code, _, stdout = runRemove(t, "OBJE.FILE")
	if code != ExitFound || !strings.Contains(stdout, "not written: 3 lines OBJE.FILE removed") {
		t.Errorf("text: exit = %d, stdout = %q", code, stdout)
	}
}

func TestRemoveJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "strip", "--format", "json", removeGED, "OBJE._OID", "O1", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report removeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if !report.Written || report.Path != "OBJE._OID" || len(report.Records) != 1 || report.Records[0] != "@O1@" ||
		report.Removed != 2 || report.Substructures != 1 || report.RecordsChanged != 1 || report.Findings == nil {
		t.Errorf("report = %+v", report)
	}
	// With no record named, xrefs is an empty array.
	_, stdout, _ = run(t, "strip", "--format", "json", removeGED, "OBJE._OID", "-o", out)
	if !strings.Contains(stdout, `"xrefs": []`) {
		t.Errorf("stdout = %s", stdout)
	}
}

// TestRemoveStdout checks that -o - puts the GEDCOM on stdout and the report
// on stderr.
func TestRemoveStdout(t *testing.T) {
	code, stdout, stderr := run(t, "strip", removeGED, "INDI._OID", "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "9001") || !strings.Contains(stdout, "1 _OID 1001\n") ||
		!strings.HasPrefix(stderr, "wrote stdout: 1 line INDI._OID removed") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}

// TestRemoveRecordErrors checks that a named record the file lacks, or of
// another type than the path's, is an error and writes nothing.
func TestRemoveRecordErrors(t *testing.T) {
	for _, tt := range []struct {
		records, want string
	}{
		{"@O1@,@O9@", "no such record: @O9@"},
		{"@I1@", "@I1@ is a record of type INDI, not OBJE"},
	} {
		out := filepath.Join(t.TempDir(), "out.ged")
		code, stdout, stderr := run(t, append([]string{"strip", removeGED, "OBJE._OID", "-o", out, "--"}, strings.Split(tt.records, ",")...)...)
		if code != ExitError || stdout != "" || !strings.Contains(stderr, tt.want) {
			t.Errorf("records %s: exit = %d, stdout = %q, stderr = %q", tt.records, code, stdout, stderr)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("records %s: a file was written (stat: %v)", tt.records, err)
		}
	}
}

func TestRemoveUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{},                                // no path
		{"_OID"},                          // no record type
		{"OBJE."},                         // empty tag in the path
		{"OBJE.oid"},                      // not a tag
		{"OBJE.NOTE.CONT"},                // a continuation line
		{"OBJE._OID", "@O1@", "", "@O2@"}, // an empty xref
	} {
		code, written, _ := runRemove(t, args...)
		if code != ExitUsage || written != "" {
			t.Errorf("remove %q: exit = %d, want %d; written = %q", args, code, ExitUsage, written)
		}
	}
	if code, _, stderr := run(t, "strip", removeGED, "OBJE._OID"); code != ExitUsage || !strings.Contains(stderr, "--output") {
		t.Errorf("no -o: exit = %d, stderr = %q", code, stderr)
	}
	if code, _, _ := run(t, "strip", removeGED, "OBJE._OID", "-o", removeGED); code != ExitUsage {
		t.Errorf("-o naming the input: exit = %d, want %d", code, ExitUsage)
	}
}

// TestRemoveRecordsFromStdin checks that "-" reads the records to edit from
// stdin, with those given beside it, and that the file can be read only once.
func TestRemoveRecordsFromStdin(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := runStdin(t, "# matched\n@O1@\n\nO2\n", "strip", "--format", "json", removeGED, "OBJE._OID", "-", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report removeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if want := []string{"@O1@", "@O2@"}; !slices.Equal(report.Records, want) {
		t.Errorf("records = %v, want %v", report.Records, want)
	}
	if code, _, _ := runStdin(t, "@O1@\n", "strip", removeGED, "OBJE._OID", "-", "-", "-o", out); code != ExitUsage {
		t.Errorf(`"-" twice: exit = %d, want %d`, code, ExitUsage)
	}
	if code, _, stderr := runStdin(t, "\n", "strip", removeGED, "OBJE._OID", "-", "-o", out); code != ExitError || !strings.Contains(stderr, "no xrefs on stdin") {
		t.Errorf("nothing on stdin: exit = %d, stderr = %q", code, stderr)
	}
}
