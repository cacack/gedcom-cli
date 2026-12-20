package cli

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stampLines are the header lines a stamp writes in place of the input's SOUR,
// followed by data, the DATA it keeps (none in a 7.0 file).
func stampLines(data string) string {
	return "1 SOUR gedcom-cli\n2 VERS " + version() + "\n2 NAME gedcom-cli\n" + data
}

// stampBody is the records of the stamp fixtures: a submitter and two people
// merge people can fold together.
const stampBody = `0 @U1@ SUBM
1 NAME Test Submitter
0 @I1@ INDI
1 NAME Ada /Example/
1 SEX F
0 @I2@ INDI
1 NAME Ada /Example/
1 SEX F
0 TRLR
`

// stampFixtures are a 5.5.1 and a 7.0 file whose header names another
// program, with its version, name and corporation, and the lines that
// describe its export (DEST, DATE, FILE), beside lines a stamp keeps. want is
// each header stamped as a new dataset (combine, extract), and edited each
// header stamped by --stamp (put, merge-*), which replaces only the SOUR. A
// 5.x stamp keeps the input's source as SOUR DATA; a 7.0 stamp writes none,
// since 7.0 deprecates HEAD.SOUR.DATA.
var stampFixtures = []struct {
	name, header, want, edited string
}{
	{
		name: "5.5.1",
		header: `0 HEAD
1 SOUR ExampleSoft
2 VERS 9.1
2 NAME Example Soft
2 CORP Example Corp
3 ADDR 1 Example Road
1 DEST ExampleDest
1 DATE 1 JAN 2020
2 TIME 12:00:00
1 SUBM @U1@
1 FILE export.ged
1 COPR Copyright Example
1 GEDC
2 VERS 5.5.1
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
1 NOTE A header note
`,
		want: "0 HEAD\n" + stampLines("2 DATA ExampleSoft\n") + `1 SUBM @U1@
1 COPR Copyright Example
1 GEDC
2 VERS 5.5.1
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
1 NOTE A header note
`,
		edited: "0 HEAD\n" + stampLines("2 DATA ExampleSoft\n") + `1 DEST ExampleDest
1 DATE 1 JAN 2020
2 TIME 12:00:00
1 SUBM @U1@
1 FILE export.ged
1 COPR Copyright Example
1 GEDC
2 VERS 5.5.1
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
1 NOTE A header note
`,
	},
	{
		name: "7.0",
		header: `0 HEAD
1 GEDC
2 VERS 7.0
1 SOUR ExampleSoft
2 VERS 9.1
2 NAME Example Soft
2 CORP Example Corp
1 DEST ExampleDest
1 DATE 1 JAN 2020
2 TIME 12:00:00
1 SUBM @U1@
1 COPR Copyright Example
1 NOTE A header note
`,
		want: "0 HEAD\n1 GEDC\n2 VERS 7.0\n" + stampLines("") + `1 SUBM @U1@
1 COPR Copyright Example
1 NOTE A header note
`,
		edited: "0 HEAD\n1 GEDC\n2 VERS 7.0\n" + stampLines("") + `1 DEST ExampleDest
1 DATE 1 JAN 2020
2 TIME 12:00:00
1 SUBM @U1@
1 COPR Copyright Example
1 NOTE A header note
`,
	},
}

// TestStampKeepsSourceData holds that a 5.x stamp carries the input's own SOUR
// DATA, with every line under it, rather than naming the input's SOUR.
func TestStampKeepsSourceData(t *testing.T) {
	header := strings.Replace(stampFixtures[0].header, "3 ADDR 1 Example Road\n",
		"3 ADDR 1 Example Road\n2 DATA Example Census Disc\n3 DATE 1 JAN 2019\n3 COPR Example Copyright\n", 1)
	in := writeTemp(t, "in.ged", header+stampBody)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "--format", "json", "extract", in, "I1", "-o", out)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := "0 HEAD\n" + stampLines("2 DATA Example Census Disc\n3 DATE 1 JAN 2019\n3 COPR Example Copyright\n")
	if got := headerText(fileText(t, out)); !strings.HasPrefix(got, want) {
		t.Errorf("header =\n%s\nwant it to start\n%s", got, want)
	}
	if !strings.Contains(stdout, `"stamped_from": "ExampleSoft"`) {
		t.Errorf("report does not give the replaced SOUR:\n%s", stdout)
	}
}

// withFlag is args, a command and its arguments, with flag after them.
func withFlag(args []string, flag string) []string {
	return append(slices.Clone(args), flag)
}

// headerText is the header of the GEDCOM text: its lines up to the first
// record.
func headerText(text string) string {
	return text[:strings.Index(text, "\n0 ")+1]
}

// findingKeys is each finding as its severity, code and xref, which do not
// depend on line numbers.
func findingKeys(findings []finding) []string {
	keys := make([]string, len(findings))
	for i, f := range findings {
		keys[i] = f.Severity + " " + f.Code + " " + string(f.XRef)
	}
	return keys
}

// TestStampNewDatasets holds that combine and extract stamp the header of the
// file they write by default, with the version 'gedcom --version' prints, so
// that validate finds nothing new, and that --keep-header writes it as read.
func TestStampNewDatasets(t *testing.T) {
	_, versionOut, _ := run(t, "--version")
	if want := "gedcom version " + version() + "\n"; versionOut != want {
		t.Fatalf("--version = %q, want %q", versionOut, want)
	}
	commands := map[string]func(in, out string) []string{
		"extract": func(in, out string) []string { return []string{"extract", in, "I1", "I2", "-o", out} },
		"combine": func(in, out string) []string { return []string{"combine", "--strategy", "zip", in, "-o", out} },
	}
	for _, fx := range stampFixtures {
		in := writeTemp(t, "in.ged", fx.header+stampBody)
		inFindings := findingKeys(validateFindings(t, in))
		for name, args := range commands {
			t.Run(fx.name+"/"+name, func(t *testing.T) {
				out := filepath.Join(t.TempDir(), "out.ged")
				code, stdout, stderr := run(t, append([]string{"--format", "json"}, args(in, out)...)...)
				if code != ExitOK {
					t.Fatalf("exit = %d, stderr = %q", code, stderr)
				}
				if !strings.Contains(stdout, `"stamped": true`) || !strings.Contains(stdout, `"stamped_from": "ExampleSoft"`) {
					t.Errorf("report does not say the header was stamped, from ExampleSoft:\n%s", stdout)
				}
				if got := headerText(fileText(t, out)); got != fx.want {
					t.Errorf("header =\n%s\nwant\n%s", got, fx.want)
				}
				for _, f := range findingKeys(validateFindings(t, out)) {
					if !slices.Contains(inFindings, f) {
						t.Errorf("validate finds %q in the stamped file, not in the input", f)
					}
				}

				code, stdout, stderr = run(t, append([]string{"--format", "json"}, withFlag(args(in, out), "--keep-header")...)...)
				if code != ExitOK {
					t.Fatalf("--keep-header: exit = %d, stderr = %q", code, stderr)
				}
				if !strings.Contains(stdout, `"stamped": false`) {
					t.Errorf("--keep-header: report says the header was stamped:\n%s", stdout)
				}
				if got := headerText(fileText(t, out)); got != fx.header {
					t.Errorf("--keep-header: header =\n%s\nwant it as read:\n%s", got, fx.header)
				}
			})
		}
	}
}

// TestStampEditingCommands holds that put and merge people write the header
// as read, and with --stamp differ from that output only in the header's SOUR
// structure, saying so in the report.
func TestStampEditingCommands(t *testing.T) {
	empty := writeTemp(t, "empty.ged", "")
	tests := []struct {
		name string
		args func(in, out string) []string
		text string // the report's line that says the header was stamped
	}{
		{"put", func(in, out string) []string { return []string{"put", in, empty, "-o", out} }, "0 unchanged, header stamped (SOUR was ExampleSoft)\n"},
		{"merge people", func(in, out string) []string { return []string{"merge", "people", in, "@I1@", "@I2@", "-o", out} }, "\nstamped\tHEAD\tExampleSoft\n"},
	}
	for _, fx := range stampFixtures {
		input := fx.header + stampBody
		in := writeTemp(t, "in.ged", input)
		for _, tt := range tests {
			t.Run(fx.name+"/"+tt.name, func(t *testing.T) {
				plain := filepath.Join(t.TempDir(), "plain.ged")
				code, stdout, stderr := run(t, tt.args(in, plain)...)
				if code != ExitOK {
					t.Fatalf("exit = %d, stderr = %q", code, stderr)
				}
				if strings.Contains(stdout, "stamped\t") || strings.Contains(stdout, "header stamped") {
					t.Errorf("report says the header was stamped:\n%s", stdout)
				}
				if got := headerText(fileText(t, plain)); got != fx.header {
					t.Errorf("header =\n%s\nwant it as read:\n%s", got, fx.header)
				}

				stamped := filepath.Join(t.TempDir(), "stamped.ged")
				code, stdout, stderr = run(t, withFlag(tt.args(in, stamped), "--stamp")...)
				if code != ExitOK {
					t.Fatalf("--stamp: exit = %d, stderr = %q", code, stderr)
				}
				if !strings.HasSuffix(stdout, tt.text) {
					t.Errorf("--stamp: report = %q, want it to end %q", stdout, tt.text)
				}
				got, want := fileText(t, stamped), fileText(t, plain)
				if headerText(got) != fx.edited {
					t.Errorf("--stamp: header =\n%s\nwant\n%s", headerText(got), fx.edited)
				}
				if got[len(headerText(got)):] != want[len(headerText(want)):] {
					t.Errorf("--stamp: the records differ from those written without it:\n%s\nwant\n%s", got, want)
				}

				_, stdout, _ = run(t, append([]string{"--format", "json"}, withFlag(tt.args(in, stamped), "--stamp")...)...)
				if !strings.Contains(stdout, `"stamped": true`) {
					t.Errorf("--stamp: JSON report does not say the header was stamped:\n%s", stdout)
				}
			})
		}
	}
}

// TestStampMergeSeveral holds that with several pairs the report says once
// that the file they share was stamped, and the text gives each pair the line.
func TestStampMergeSeveral(t *testing.T) {
	in := writeTemp(t, "in.ged", stampFixtures[0].header+strings.Replace(stampBody, "0 TRLR\n", "0 @I3@ INDI\n1 NAME Ada /Example/\n0 TRLR\n", 1))
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "merge", "people", "--stamp", "--format", "json", in, "@I1@", "@I2@", "@I3@", "-o", out)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var report mergeRunReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || len(report.Merges) != 2 {
		t.Fatalf("%v, %d reports:\n%s", err, len(report.Merges), stdout)
	}
	if !report.Stamped || report.StampedFrom == nil || *report.StampedFrom != "ExampleSoft" {
		t.Errorf("stamped = %v, stamped_from = %v; want true and ExampleSoft", report.Stamped, report.StampedFrom)
	}

	code, stdout, stderr = run(t, "merge", "people", "--stamp", in, "@I1@", "@I2@", "@I3@", "-o", out)
	if code != ExitOK {
		t.Fatalf("text: exit = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"@I1@\t@I2@\tstamped\tHEAD\tExampleSoft\n", "@I1@\t@I3@\tstamped\tHEAD\tExampleSoft\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text report lacks %q:\n%s", want, stdout)
		}
	}
}

// TestStampHelp holds that each command that writes a header says what it
// does to it.
func TestStampHelp(t *testing.T) {
	for _, tt := range []struct {
		cmd  string
		says []string
	}{
		{"combine", []string{"--keep-header", "header is then stamped", "A stamped header names this tool"}},
		{"extract", []string{"--keep-header", "The header is the input's, stamped", "A stamped header names this tool"}},
		{"put", []string{"--stamp", "The header is written as read", "A stamped header names this tool"}},
		{"merge people", []string{"--stamp", "The header is written as read", "A stamped header names this tool"}},
		{"merge families", []string{"--stamp", "The header is written as read"}},
		{"merge sources", []string{"--stamp", "The header is written as read"}},
		{"merge repositories", []string{"--stamp", "The header is written as read"}},
		{"merge media", []string{"--stamp", "The header is written as read"}},
	} {
		_, stdout, _ := run(t, append(strings.Fields(tt.cmd), "--help")...)
		for _, want := range tt.says {
			if !strings.Contains(stdout, want) {
				t.Errorf("%s --help lacks %q", tt.cmd, want)
			}
		}
	}
}
