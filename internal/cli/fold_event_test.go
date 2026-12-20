package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// foldEventGED holds an individual (@I1@) with two births on one date, one
// at a state and one at a town in it, each with its own citation, and two
// residences at one address, the second with a date, a note and a cited
// page; and a family (@F1@) with two marriages, one with a place and one
// with a date and a citation.
const foldEventGED = "testdata/fold-event.ged"

// foldedBirth is @I1@'s births as fold-event writes them with --keep 2 --drop
// 1 --note-prefix "Also given as ": the town's birth, with the state's
// citation and a note of the state.
const foldedBirth = "1 BIRT\n" +
	"2 DATE 7 DEC 1977\n" +
	"2 PLAC Springfield, Example, Ohio, USA\n" +
	"2 SOUR @S2@\n" +
	"2 SOUR @S1@\n" +
	"2 NOTE Also given as PLAC Ohio, USA\n"

// inputBirths is @I1@'s two births as foldEventGED holds them.
const inputBirths = "1 BIRT\n" +
	"2 DATE 7 DEC 1977\n" +
	"2 PLAC Ohio, USA\n" +
	"2 SOUR @S1@\n" +
	"1 BIRT\n" +
	"2 DATE 7 DEC 1977\n" +
	"2 PLAC Springfield, Example, Ohio, USA\n" +
	"2 SOUR @S2@\n"

// TestFoldEventChangesOnlyTheFoldedEvents is the issue's example: the births
// fold into the town's, the state's place is noted, and every other line of
// the file, every other record included, is written as read. It holds
// fold-event to C2 in changingWriteCommands.
func TestFoldEventChangesOnlyTheFoldedEvents(t *testing.T) {
	input := readFile(t, foldEventGED)
	if !strings.Contains(input, inputBirths) {
		t.Fatalf("fixture lacks the births:\n%s", input)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "fold-event", foldEventGED, "@I1@", "BIRT", "--keep", "2", "--drop", "1", "--note-prefix", "Also given as ", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := strings.Replace(input, inputBirths, foldedBirth, 1)
	if got := readFile(t, out); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if got := readFile(t, foldEventGED); got != input {
		t.Error("input file changed")
	}
	wantReport := "wrote " + out + ": 1 event folded, 1 conflict noted\n" +
		"folded\t@I1@\tBIRT\t1 BIRT | 2 DATE 7 DEC 1977 | 2 PLAC Ohio, USA | 2 SOUR @S1@\t" +
		"1 BIRT | 2 DATE 7 DEC 1977 | 2 PLAC Springfield, Example, Ohio, USA | 2 SOUR @S2@ | 2 SOUR @S1@ | 2 NOTE Also given as PLAC Ohio, USA\n" +
		"noted\t@I1@\tBIRT\t2 PLAC Ohio, USA\t2 PLAC Springfield, Example, Ohio, USA\n"
	if stdout != wantReport {
		t.Errorf("report:\n%s\nwant:\n%s", stdout, wantReport)
	}
}

// TestFoldEventConflictWithoutPrefix checks that a conflict with no
// --note-prefix writes nothing, exits 1, and names the record, the tag and
// the conflicting lines.
func TestFoldEventConflictWithoutPrefix(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "fold-event", foldEventGED, "@I1@", "BIRT", "--keep", "2", "--drop", "1", "-o", out)
	if code != ExitFound {
		t.Fatalf("exit = %d, want %d, stderr = %q", code, ExitFound, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("%s was written", out)
	}
	for _, want := range []string{
		"not written: 0 events folded, 0 conflicts noted, 1 fold refused\n",
		"conflict\t@I1@\tBIRT\t2 PLAC Ohio, USA\t2 PLAC Springfield, Example, Ohio, USA\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("report lacks %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "1 conflict and no --note-prefix") {
		t.Errorf("stderr = %q", stderr)
	}
}

// TestFoldEventMovesLines checks that a line both events hold identically is
// written once and that every line only the dropped event has (a date, a
// note, a citation with its page) goes under the kept event with everything
// beneath it, for an individual and for a family.
func TestFoldEventMovesLines(t *testing.T) {
	input := readFile(t, foldEventGED)
	tests := []struct {
		name       string
		args       []string
		before     string
		after      string
		wantReport string
	}{
		{
			name:   "residences",
			args:   []string{"@I1@", "RESI", "--keep", "1", "--drop", "2"},
			before: "1 RESI\n2 ADDR 1 First Street\n1 RESI\n2 DATE 1990\n2 ADDR 1 First Street\n2 NOTE From the directory\n2 SOUR @S1@\n3 PAGE p. 7\n",
			after:  "1 RESI\n2 ADDR 1 First Street\n2 DATE 1990\n2 NOTE From the directory\n2 SOUR @S1@\n3 PAGE p. 7\n",
		},
		{
			name:   "marriages",
			args:   []string{"F1", "MARR", "--keep", "1", "--drop", "2"},
			before: "1 MARR\n2 PLAC Exampletown Chapel\n1 MARR\n2 DATE 12 JUN 2000\n2 SOUR @S2@\n",
			after:  "1 MARR\n2 PLAC Exampletown Chapel\n2 DATE 12 JUN 2000\n2 SOUR @S2@\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			code, stdout, stderr := run(t, append(append([]string{"fold-event", foldEventGED}, tt.args...), "-o", out)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if !strings.Contains(input, tt.before) {
				t.Fatalf("fixture lacks:\n%s", tt.before)
			}
			if got, want := readFile(t, out), strings.Replace(input, tt.before, tt.after, 1); got != want {
				t.Errorf("output:\n%s\nwant:\n%s", got, want)
			}
			if !strings.Contains(stdout, "1 event folded, 0 conflicts noted\n") {
				t.Errorf("report:\n%s", stdout)
			}
		})
	}
}

// TestFoldEventUsageErrors checks that the same event twice, a position
// below 1 and the other mistakes in naming a fold exit 2, that a record or
// event the file does not have exits 3, and that neither writes anything.
func TestFoldEventUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"keep past the last", []string{"@I1@", "BIRT", "--keep", "3", "--drop", "1"}, ExitError, "@I1@ has 2 BIRT lines; keep 3 names none"},
		{"drop of zero", []string{"@I1@", "BIRT", "--keep", "1", "--drop", "0"}, ExitUsage, "keep and drop are positions, counted from 1"},
		{"a tag the record lacks", []string{"@I1@", "DEAT", "--keep", "1", "--drop", "2"}, ExitError, "@I1@ has 0 DEAT lines; keep 1 names none"},
		{"the same twice", []string{"@I1@", "BIRT", "--keep", "1", "--drop", "1"}, ExitUsage, "keep and drop are both BIRT 1 of @I1@"},
		{"no such record", []string{"@I9@", "BIRT", "--keep", "1", "--drop", "2"}, ExitError, "no such record: @I9@"},
		{"a source", []string{"@S1@", "TITL", "--keep", "1", "--drop", "2"}, ExitError, "@S1@ is a SOUR record; want an individual or a family"},
		{"no drop", []string{"@I1@", "BIRT", "--keep", "1"}, ExitUsage, "name the events to fold with --keep and --drop"},
		{"an invalid tag", []string{"@I1@", "birt", "--keep", "1", "--drop", "2"}, ExitUsage, `invalid tag "birt"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			code, stdout, stderr := run(t, append(append([]string{"fold-event", foldEventGED}, tt.args...), "-o", out)...)
			if code != tt.code {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, tt.code, stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr = %q, want %q", stderr, tt.want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q", stdout)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s was written", out)
			}
		})
	}
}

// TestFoldEventBatch checks that --batch applies every row, counting
// positions in the input, or none: a bad row, or a row with a conflict and
// no prefix, writes no file and the report names its line.
func TestFoldEventBatch(t *testing.T) {
	input := readFile(t, foldEventGED)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.ged")

	// The births fold after the residences, by their positions in the input.
	batch := writeTemp(t, "folds.tsv", "# xref\ttag\tkeep\tdrop\n@I1@\tRESI\t1\t2\n\n@F1@\tMARR\t1\t2\nI1\tBIRT\t2\t1\n")
	code, stdout, stderr := run(t, "fold-event", foldEventGED, "--batch", batch, "--note-prefix", "Also given as ", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := strings.Replace(input, inputBirths, foldedBirth, 1)
	want = strings.Replace(want, "1 RESI\n2 ADDR 1 First Street\n1 RESI\n2 DATE 1990\n2 ADDR 1 First Street\n", "1 RESI\n2 ADDR 1 First Street\n2 DATE 1990\n", 1)
	want = strings.Replace(want, "1 MARR\n2 PLAC Exampletown Chapel\n1 MARR\n", "1 MARR\n2 PLAC Exampletown Chapel\n", 1)
	if got := readFile(t, out); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	for _, line := range []string{"wrote " + out + ": 3 events folded, 1 conflict noted\n", "row 2\tfolded\t@I1@\tRESI\t", "row 4\tfolded\t@F1@\tMARR\t", "row 5\tfolded\t@I1@\tBIRT\t", "row 5\tnoted\t@I1@\tBIRT\t2 PLAC Ohio, USA\t"} {
		if !strings.Contains(stdout, line) {
			t.Errorf("report lacks %q:\n%s", line, stdout)
		}
	}

	bad := []struct {
		name, rows string
		code       int
		want       string
	}{
		{"a bad row", "@I1@\tRESI\t1\t2\n@I1@\tBIRT\t1\t3\n", ExitError, "line 2: @I1@ has 2 BIRT lines; drop 3 names none"},
		{"a short row", "@I1@\tRESI\t1\t2\n@I1@\tBIRT\t1\n", ExitError, "line 2: want xref, tag, keep and drop, tab-separated"},
		{"not a number", "@I1@\tRESI\tfirst\t2\n", ExitError, "line 1: keep and drop must be numbers"},
		{"keep and drop the same", "@I1@\tRESI\t1\t1\n", ExitError, "line 1: keep and drop are both RESI 1 of @I1@"},
		{"an invalid tag", "@I1@\tbirt\t1\t2\n", ExitError, `line 1: invalid tag "birt"`},
		{"a drop dropped before", "@I1@\tRESI\t1\t2\n@I1@\tRESI\t1\t2\n", ExitError, "line 2: RESI 2 of @I1@ was dropped by "},
		{"a keep dropped before", "@I1@\tRESI\t1\t2\n@I1@\tRESI\t2\t1\n", ExitError, "line 2: RESI 2 of @I1@ was dropped by "},
		{"a conflict", "@I1@\tRESI\t1\t2\n@I1@\tBIRT\t2\t1\n", ExitFound, "1 conflict and no --note-prefix"},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			code, stdout, stderr := run(t, "fold-event", foldEventGED, "--batch", writeTemp(t, "folds.tsv", tt.rows), "-o", out)
			if code != tt.code {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, tt.code, stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr = %q, want %q", stderr, tt.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s was written", out)
			}
			if tt.code == ExitFound && !strings.Contains(stdout, "row 2\tconflict\t@I1@\tBIRT\t2 PLAC Ohio, USA\t") {
				t.Errorf("report does not name the row:\n%s", stdout)
			}
		})
	}

	// A --batch with no rows folds nothing and writes the file as read.
	empty := filepath.Join(dir, "empty.ged")
	code, _, stderr = run(t, "fold-event", foldEventGED, "--batch", writeTemp(t, "empty.tsv", "# nothing\n\n"), "-o", empty)
	if code != ExitOK || stderr != "" {
		t.Errorf("an empty --batch: exit = %d, stderr = %q", code, stderr)
	} else if got := readFile(t, empty); got != input {
		t.Errorf("an empty --batch: output:\n%s\nwant the input", got)
	}

	code, _, stderr = run(t, "fold-event", foldEventGED, "@I1@", "--batch", batch, "-o", out)
	if code != ExitUsage || !strings.Contains(stderr, "give <file> alone") {
		t.Errorf("--batch with an xref: exit = %d, stderr = %q", code, stderr)
	}
	code, _, stderr = run(t, "fold-event", foldEventGED, "--batch", batch, "--keep", "1", "-o", out)
	if code != ExitUsage || !strings.Contains(stderr, "give neither --keep nor --drop") {
		t.Errorf("--batch with --keep: exit = %d, stderr = %q", code, stderr)
	}
}

// TestFoldEventJSONAndStdout checks the JSON report, and that -o - puts the
// GEDCOM on stdout and the report on stderr.
func TestFoldEventJSONAndStdout(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "fold-event", "--format", "json", foldEventGED, "@I1@", "BIRT", "--keep", "2", "--drop", "1", "--note-prefix", "Also given as ", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got foldEventReport
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := foldEventReport{
		writeReport: writeReport{Input: foldEventGED, Output: out, Written: true},
		Folded: []foldEventFold{{
			XRef: "@I1@", Tag: "BIRT", Keep: 2, Drop: 1,
			Lines: []string{"1 BIRT", "2 DATE 7 DEC 1977", "2 PLAC Ohio, USA", "2 SOUR @S1@"},
			Into:  strings.Split(strings.TrimSuffix(foldedBirth, "\n"), "\n"),
			Noted: []foldEventConflict{{Lines: []string{"2 PLAC Ohio, USA"}, Kept: []string{"2 PLAC Springfield, Example, Ohio, USA"}}},
		}},
		Refused:  []foldEventFold{},
		Findings: []finding{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("report:\n%+v\nwant:\n%+v", got, want)
	}

	code, stdout, stderr = run(t, "fold-event", foldEventGED, "@I1@", "BIRT", "--keep", "2", "--drop", "1", "--note-prefix", "Also given as ", "-o", "-")
	if code != ExitOK {
		t.Fatalf("-o -: exit = %d, stderr = %q", code, stderr)
	}
	if !strings.HasPrefix(stdout, "0 HEAD\n") || !strings.Contains(stdout, foldedBirth) {
		t.Errorf("stdout is not the folded GEDCOM:\n%s", stdout)
	}
	if !strings.HasPrefix(stderr, "wrote stdout: 1 event folded") {
		t.Errorf("stderr = %q", stderr)
	}
}

// TestFoldEventRefusesANonEvent checks that naming two lines that are not
// events or attributes (two NAMEs) exits 1 and writes nothing.
func TestFoldEventRefusesANonEvent(t *testing.T) {
	in := writeTemp(t, "names.ged", strings.Replace(readFile(t, foldEventGED), "1 NAME Ann /Example/\n", "1 NAME Ann /Example/\n1 NAME Anne /Example/\n", 1))
	out := filepath.Join(t.TempDir(), "out.ged")
	code, _, stderr := run(t, "fold-event", in, "@I1@", "NAME", "--keep", "1", "--drop", "2", "-o", out)
	if code != ExitError {
		t.Fatalf("exit = %d, want %d, stderr = %q", code, ExitError, stderr)
	}
	if !strings.Contains(stderr, "not an event or attribute") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("%s was written", out)
	}
}
