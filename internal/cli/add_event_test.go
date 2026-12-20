package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// addEventGED is a 5.5.1 file of two people, a family with no events and a
// CHAN, a family with a MARR, and two sources.
const addEventGED = "testdata/add-event.ged"

// addEventTable is the header row of an add-event table.
const addEventTable = "xref\ttag\tdate\tsource\tpage\n"

// runAddEvent runs add-event on in with a table of rows (the header row is
// added), returning the exit code, the file written ("" if none), stdout and
// stderr.
func runAddEvent(t *testing.T, in, rows string, args ...string) (code int, written, stdout, stderr string) {
	t.Helper()
	table := writeTemp(t, "events.tsv", addEventTable+rows)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr = run(t, append(append([]string{"add-event"}, args...), in, table, "-o", out)...)
	got, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, string(got), stdout, stderr
}

// TestAddEventAddsOnlyTheEvents checks the whole output against the input:
// the events are added at the end of their records, and every other line is
// as read.
func TestAddEventAddsOnlyTheEvents(t *testing.T) {
	input := readFixture(t, addEventGED)
	f12 := "1 CHAN\n2 DATE 1 JAN 2020\n"
	f30 := "1 MARR\n2 DATE 1920\n"
	tests := []struct {
		name string
		rows string
		args []string
		want string
		text []string
	}{
		{"family events with citations",
			"@F12@\tMARR\t3 MAY 1901\t@S4@\tLedger, row 17\n@F12@\tDIV\t1910\t@S4@\tLedger, row 17\n",
			nil,
			replaceOnce(t, input, f12, f12+"1 MARR\n2 DATE 3 MAY 1901\n2 SOUR @S4@\n3 PAGE Ledger, row 17\n1 DIV\n2 DATE 1910\n2 SOUR @S4@\n3 PAGE Ledger, row 17\n"),
			[]string{"wrote ", ": 2 events added, 2 citations, 1 record changed, 0 refused\n",
				"  added\t@F12@\tMARR\t3 MAY 1901\t1 citation\trow 2\n", "  added\t@F12@\tDIV\t1910\t1 citation\trow 3\n"}},
		// Rows that share record, tag and date are one event.
		{"one event, two citations",
			"@F30@\tMARR\tJUN 1922\t@S4@\tLedger, rows 40 and 41\n@F30@\tMARR\tJUN 1922\t@S5@\tLedger, row 8\n",
			[]string{"--repeat"},
			replaceOnce(t, input, f30, f30+"1 MARR\n2 DATE JUN 1922\n2 SOUR @S4@\n3 PAGE Ledger, rows 40 and 41\n2 SOUR @S5@\n3 PAGE Ledger, row 8\n"),
			[]string{": 1 event added, 2 citations, 1 record changed, 0 refused\n", "  added\t@F30@\tMARR\tJUN 1922\t2 citations\trows 2, 3\n"}},
		// An individual event, with no citation, a source with no page, and
		// a date written with capitals.
		{"individual events",
			"@I1@\tDEAT\t9 oct 1950\t\t\n@I2@\tBURI\tabt 1960\t@S5@\t\n",
			nil,
			replaceOnce(t, replaceOnce(t, input,
				"1 BIRT\n2 DATE 1 JAN 1880\n1 FAMS @F12@\n", "1 BIRT\n2 DATE 1 JAN 1880\n1 FAMS @F12@\n1 DEAT\n2 DATE 9 OCT 1950\n"),
				"1 SEX M\n1 FAMS @F12@\n", "1 SEX M\n1 FAMS @F12@\n1 BURI\n2 DATE ABT 1960\n2 SOUR @S5@\n"),
			[]string{": 2 events added, 1 citation, 2 records changed, 0 refused\n", "  added\t@I1@\tDEAT\t9 OCT 1950\t0 citations\trow 2\n"}},
		// A date as written and in capitals is one event.
		{"dates grouped as written", "@F12@\tMARR\t3 May 1901\t@S4@\t\n@F12@\tMARR\t3 MAY 1901\t@S5@\t\n", nil,
			replaceOnce(t, input, f12, f12+"1 MARR\n2 DATE 3 MAY 1901\n2 SOUR @S4@\n2 SOUR @S5@\n"),
			[]string{"  added\t@F12@\tMARR\t3 MAY 1901\t2 citations\trows 2, 3\n"}},
		// Refused: the record has a MARR; the other event is still added.
		{"existing event refused", "@F30@\tMARR\tJUN 1922\t@S4@\t\n@F12@\tDIV\t1910\t\t\n", nil,
			replaceOnce(t, input, f12, f12+"1 DIV\n2 DATE 1910\n"),
			[]string{": 1 event added, 0 citations, 1 record changed, 1 refused\n", "  refused\t@F30@\tMARR\tJUN 1922\thas MARR at line 23\trow 2\n"}},
		// Two events of one tag on a record: the second has the first.
		{"second event of the table refused", "@F12@\tMARR\t1901\t\t\n@F12@\tMARR\t1902\t\t\n", nil,
			replaceOnce(t, input, f12, f12+"1 MARR\n2 DATE 1901\n"),
			[]string{": 1 event added, 0 citations, 1 record changed, 1 refused\n", "  refused\t@F12@\tMARR\t1902\thas MARR\trow 3\n"}},
		{"repeat", "@F12@\tMARR\t1901\t\t\n@F12@\tMARR\t1902\t\t\n@F30@\tMARR\t1922\t\t\n", []string{"--repeat"},
			replaceOnce(t, replaceOnce(t, input, f12, f12+"1 MARR\n2 DATE 1901\n1 MARR\n2 DATE 1902\n"), f30, f30+"1 MARR\n2 DATE 1922\n"),
			[]string{": 3 events added, 0 citations, 2 records changed, 0 refused\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout, stderr := runAddEvent(t, addEventGED, tt.rows, tt.args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if got != tt.want {
				t.Errorf("output:\n%s\nwant:\n%s", got, tt.want)
			}
			for _, want := range tt.text {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, stdout)
				}
			}
		})
	}
}

// TestAddEventVersion70 checks individual and family events in a 7.0 file,
// whose dates lose their leading zeros, and the grammar check of 7.0.
func TestAddEventVersion70(t *testing.T) {
	const head = "0 HEAD\n1 GEDC\n2 VERS 7.0\n"
	const records = "0 @I1@ INDI\n1 NAME Ada /Example/\n0 @F1@ FAM\n1 WIFE @I1@\n0 @S1@ SOUR\n1 TITL Example register\n0 TRLR\n"
	in := writeTemp(t, "seven.ged", head+records)
	code, got, stdout, stderr := runAddEvent(t, in, "@I1@\tDEAT\t07 Jun 1950\t@S1@\tp. 3\n@F1@\tDIV\t1940\t\t\n")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := head + "0 @I1@ INDI\n1 NAME Ada /Example/\n1 DEAT\n2 DATE 7 JUN 1950\n2 SOUR @S1@\n3 PAGE p. 3\n0 @F1@ FAM\n1 WIFE @I1@\n1 DIV\n2 DATE 1940\n0 @S1@ SOUR\n1 TITL Example register\n0 TRLR\n"
	if got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(stdout, ": 2 events added, 1 citation, 2 records changed, 0 refused\n") {
		t.Errorf("stdout = %q", stdout)
	}

	code, got, stdout, _ = runAddEvent(t, in, "@F1@\tBIRT\t1940\t\t\n")
	if code != ExitFound || got != "" || !strings.Contains(stdout, "UNEXPECTED_SUBSTRUCTURE") {
		t.Errorf("BIRT on a family: exit = %d, written = %v, stdout = %q; want exit 1, nothing written", code, got != "", stdout)
	}
}

// TestAddEventFailsWritingNothing checks that a table the run cannot apply
// writes nothing and exits 1, reporting the reason.
func TestAddEventFailsWritingNothing(t *testing.T) {
	tests := []struct {
		name string
		rows string
		want []string // in stdout and stderr
	}{
		{"no such record", "@F99@\tMARR\t1901\t\t\n@F12@\tMARR\t1901\t@S9@\t\n",
			[]string{"events.tsv line 2: no such record: @F99@", "events.tsv line 3: source: no such record: @S9@"}},
		{"source not a SOUR record", "@F12@\tMARR\t1901\t@I1@\t\n", []string{"line 2: source @I1@ is a INDI record; want a SOUR record"}},
		{"unparsed date", "@F12@\tMARR\t3 Mayday 1901\t\t\n", []string{`line 2: date "3 Mayday 1901": `}},
		{"invalid tag", "@F12@\tmarr\t1901\t\t\n", []string{`line 2: invalid tag "marr"`}},
		{"missing cells", "\tMARR\t1901\t\t\n@F12@\t\t1901\t\t\n@F12@\tMARR\t\t\t\n", []string{"line 2: no xref", "line 3: no tag", "line 4: no date"}},
		{"page with no source", "@F12@\tMARR\t1901\t\tp. 3\n", []string{"line 2: a page needs a source"}},
		{"repeated row", "@F12@\tMARR\t1901\t@S4@\tp. 3\n@F12@\tMARR\t1901\t@S4@\tp. 3\n", []string{"line 3: repeats line 2"}},
		{"repeated citation", "@F12@\tMARR\t1901\t@S4@\t\n@F12@\tMARR\t1901\tS4\t\n", []string{"line 3: repeats a citation of @F12@ MARR 1901"}},
		// The grammar check, not the command, says which tags a record takes.
		{"family event on an individual", "@I1@\tMARR\t1901\t\t\n",
			[]string{"not written: 1 event added", "@I1@\tUNEXPECTED_SUBSTRUCTURE\tMARR is not permitted under INDI", "the edit adds 1 finding"}},
		{"individual event on a family", "@F12@\tBIRT\t1901\t\t\n", []string{"@F12@\tUNEXPECTED_SUBSTRUCTURE\tBIRT is not permitted under FAM"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, got, stdout, stderr := runAddEvent(t, addEventGED, tt.rows)
			// A table that cannot be applied is an error; one applied and then
			// refused by validation is reported, and found.
			wantCode := ExitError
			if strings.Contains(stdout, "not written") {
				wantCode = ExitFound
			}
			if code != wantCode || got != "" {
				t.Fatalf("exit = %d, written = %v; want exit %d and nothing written", code, got != "", wantCode)
			}
			for _, want := range tt.want {
				if !strings.Contains(stdout+stderr, want) {
					t.Errorf("output lacks %q:\nstdout: %s\nstderr: %s", want, stdout, stderr)
				}
			}
		})
	}
}

func TestAddEventTableErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	for name, table := range map[string]string{
		"no header":      "",
		"missing column": "xref\ttag\n",
		"column twice":   "xref\ttag\tdate\tdate\n",
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := run(t, "add-event", addEventGED, writeTemp(t, "events.tsv", table), "-o", out)
			if code != ExitError || stderr == "" {
				t.Errorf("exit = %d, stderr = %q; want exit 1 with an error", code, stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s written", out)
			}
		})
	}
	if code, _, _ := run(t, "add-event", addEventGED, writeTemp(t, "events.tsv", addEventTable)); code != ExitUsage {
		t.Errorf("no -o: exit = %d, want %d", code, ExitUsage)
	}
}

func TestAddEventJSON(t *testing.T) {
	code, _, stdout, _ := runAddEvent(t, addEventGED,
		"@F30@\tMARR\tJUN 1922\t@S4@\tLedger, rows 40 and 41\n@F12@\tMARR\t3 MAY 1901\t@S4@\tLedger, row 17\n@F12@\tMARR\t3 MAY 1901\t@S5@\t\n",
		"--format", "json")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	var report struct {
		Written        bool `json:"written"`
		Added          int  `json:"events_added"`
		Citations      int  `json:"citations_added"`
		RecordsChanged int  `json:"records_changed"`
		Events         []struct {
			XRef      string `json:"xref"`
			Tag       string `json:"tag"`
			Date      string `json:"date"`
			Citations []struct {
				Source string `json:"source"`
				Page   string `json:"page"`
			} `json:"citations"`
			Rows []int `json:"rows"`
		} `json:"events"`
		Refused []struct {
			XRef     string `json:"xref"`
			Existing int    `json:"existing_line"`
			Rows     []int  `json:"rows"`
		} `json:"refused"`
		Findings []any `json:"findings"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if !report.Written || report.Added != 1 || report.Citations != 2 || report.RecordsChanged != 1 || report.Findings == nil {
		t.Errorf("report = %+v", report)
	}
	if len(report.Events) != 1 || report.Events[0].XRef != "@F12@" || report.Events[0].Date != "3 MAY 1901" ||
		len(report.Events[0].Citations) != 2 || report.Events[0].Citations[0].Page != "Ledger, row 17" || report.Events[0].Citations[1].Source != "@S5@" {
		t.Errorf("events = %+v", report.Events)
	}
	if len(report.Refused) != 1 || report.Refused[0].XRef != "@F30@" || report.Refused[0].Existing != 23 || report.Refused[0].Rows[0] != 2 {
		t.Errorf("refused = %+v", report.Refused)
	}
}

// TestAddEventJSONRefusedByTable checks that an event refused because an
// earlier event of the table added its tag says so with a null
// "existing_line" and that event's table rows in "existing_rows".
func TestAddEventJSONRefusedByTable(t *testing.T) {
	code, _, stdout, _ := runAddEvent(t, addEventGED,
		"@F12@\tMARR\t3 MAY 1901\t\t\n@F12@\tMARR\t1902\t\t\n", "--format", "json")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	var report struct {
		Refused []map[string]any `json:"refused"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(report.Refused) != 1 {
		t.Fatalf("refused = %+v", report.Refused)
	}
	if existing, ok := report.Refused[0]["existing_line"]; !ok || existing != nil {
		t.Errorf("refused[0] existing_line = %v (present %v), want null", existing, ok)
	}
	if rows := report.Refused[0]["existing_rows"]; !reflect.DeepEqual(rows, []any{float64(2)}) {
		t.Errorf("refused[0] existing_rows = %v, want [2]", rows)
	}
}

// TestAddEventStdout checks -o -: the file on stdout, the report on stderr.
func TestAddEventStdout(t *testing.T) {
	table := writeTemp(t, "events.tsv", addEventTable+"@F12@\tDIV\t1910\t\t\n")
	code, stdout, stderr := run(t, "add-event", addEventGED, table, "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "1 DIV\n2 DATE 1910\n0 @F30@ FAM\n") || !strings.HasPrefix(stderr, "wrote stdout: 1 event added") {
		t.Errorf("stdout = %q\nstderr = %q", stdout, stderr)
	}
}

func TestAddEventHelpDocumentsColumns(t *testing.T) {
	_, stdout, _ := run(t, "add-event", "--help")
	for _, want := range []string{"xref", "tag", "date", "source", "page", "--repeat"} {
		if !strings.Contains(stdout, "  "+want) {
			t.Errorf("help lacks %q:\n%s", want, stdout)
		}
	}
}
