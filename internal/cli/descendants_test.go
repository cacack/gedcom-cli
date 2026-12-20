package cli

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// register is a synthetic three-generation family for descendants --number:
// Adam's children Carl, Dora and Ella are in CHIL order Dora, Carl, Ella,
// Ella is childless, and Carl's children Gary and Hope are in CHIL order
// Hope, Gary.
const register = "testdata/register.ged"

// registerDoubled is Al with a doubled FAMS line to F1, which lists Bo twice
// and then Cy: a doubled link is not a second path.
const registerDoubled = "testdata/register-doubled.ged"

const (
	ngsqOfI1 = "1\t+\t\t\t\t0\t@I1@\tAdam /Example/\t1900\t1970\tfalse\t\n" +
		"2\t+\ti\t1\t@F1@\t1\t@I3@\tCarl /Example/\t1930\t1990\tfalse\t\n" +
		"3\t+\tii\t1\t@F1@\t1\t@I4@\tDora /Example/\t1932\t1999\tfalse\t\n" +
		"4\t\tiii\t1\t@F1@\t1\t@I5@\tElla /Example/\t1935\t2000\tfalse\t\n" +
		"5\t\ti\t2\t@F2@\t2\t@I8@\tGary /Example/\t1955\t2010\tfalse\t\n" +
		"6\t\tii\t2\t@F2@\t2\t@I9@\tHope /Example/\t1958\t2015\tfalse\t\n" +
		"7\t\ti\t3\t@F3@\t2\t@I10@\tJack /Sample/\t1960\t2020\tfalse\t\n"
	registerOfI1 = "1\t+\t\t\t\t0\t@I1@\tAdam /Example/\t1900\t1970\tfalse\t\n" +
		"2\t+\ti\t1\t@F1@\t1\t@I3@\tCarl /Example/\t1930\t1990\tfalse\t\n" +
		"3\t+\tii\t1\t@F1@\t1\t@I4@\tDora /Example/\t1932\t1999\tfalse\t\n" +
		"\t\tiii\t1\t@F1@\t1\t@I5@\tElla /Example/\t1935\t2000\tfalse\t\n" +
		"\t\ti\t2\t@F2@\t2\t@I8@\tGary /Example/\t1955\t2010\tfalse\t\n" +
		"\t\tii\t2\t@F2@\t2\t@I9@\tHope /Example/\t1958\t2015\tfalse\t\n" +
		"\t\ti\t3\t@F3@\t2\t@I10@\tJack /Sample/\t1960\t2020\tfalse\t\n"
	// collapseOfI1 is chartDescendantsCollapse's report from Hal: Bob and
	// Cora, his grandchildren, marry, so Ann is reached through both. She
	// is numbered once, under Bob, in both styles, and her mention under
	// Cora refers to that number.
	collapseOfI1 = "1\t+\t\t\t\t0\t@I1@\tHal /Example/\t1900\t1970\tfalse\t\n" +
		"2\t+\ti\t1\t@F1@\t1\t@I3@\tDan /Example/\t1930\t1990\tfalse\t\n" +
		"3\t+\tii\t1\t@F1@\t1\t@I4@\tGina /Example/\t1933\t1999\tfalse\t\n" +
		"4\t+\ti\t2\t@F2@\t2\t@I7@\tBob /Example/\t1960\t2020\tfalse\t\n" +
		"5\t+\ti\t3\t@F3@\t2\t@I8@\tCora /Sample/\t1962\t2021\tfalse\t\n" +
		"6\t\ti\t4\t@F4@\t3\t@I9@\tAnn /Example/\t1990\t\ttrue\t\n" +
		"\t\ti\t5\t@F4@\t3\t@I9@\tAnn /Example/\t\t\ttrue\tsee 6\n"
)

// TestDescendantsNumber checks --number's numbering, carried-forward marks,
// child numerals in birth order, its rows for a descendant reached twice,
// and --generations.
func TestDescendantsNumber(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"ngsq", []string{"--number", "ngsq", register, "@I1@"}, ngsqOfI1},
		{"register", []string{"--number", "register", register, "I1"}, registerOfI1},
		{"ngsq, descendants marry", []string{"--number", "ngsq", chartDescendantsCollapse, "@I1@"}, collapseOfI1},
		{"register, descendants marry", []string{"--number", "register", chartDescendantsCollapse, "@I1@"}, collapseOfI1},
		{"register, generations 1", []string{"--number", "register", "--generations", "1", register, "@I1@"},
			"1\t+\t\t\t\t0\t@I1@\tAdam /Example/\t1900\t1970\tfalse\t\n" +
				"\t\ti\t1\t@F1@\t1\t@I3@\tCarl /Example/\t1930\t1990\tfalse\t\n" +
				"\t\tii\t1\t@F1@\t1\t@I4@\tDora /Example/\t1932\t1999\tfalse\t\n" +
				"\t\tiii\t1\t@F1@\t1\t@I5@\tElla /Example/\t1935\t2000\tfalse\t\n"},
		{"register, doubled links", []string{"--number", "register", registerDoubled, "@I1@"},
			"1\t+\t\t\t\t0\t@I1@\tAl /Example/\t\t\ttrue\t\n" +
				"\t\ti\t1\t@F1@\t1\t@I2@\tBo /Example/\t\t\ttrue\t\n" +
				"\t\tii\t1\t@F1@\t1\t@I3@\tCy /Example/\t\t\ttrue\t\n"},
		{"no descendants", []string{"--number", "register", register, "@I5@"}, "1\t\t\t\t\t0\t@I5@\tElla /Example/\t1935\t2000\tfalse\t\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"descendants", "--reference-year", referenceYear}, tt.args...)
			code, stdout, stderr := run(t, args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout =\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
}

// TestDescendantsNumberJSON checks that --format json carries the same
// numbers, numerals, marks and references as the text.
func TestDescendantsNumberJSON(t *testing.T) {
	for _, tt := range []struct {
		style, file, text string
	}{{"ngsq", register, ngsqOfI1}, {"register", register, registerOfI1}, {"register", chartDescendantsCollapse, collapseOfI1}} {
		code, stdout, stderr := run(t, "descendants", "--number", tt.style, "--format", "json", "--reference-year", referenceYear, tt.file, "@I1@")
		if code != ExitOK || stderr != "" {
			t.Fatalf("%s %s: exit = %d, stderr = %q", tt.style, tt.file, code, stderr)
		}
		var got []map[string]any
		if err := unmarshalKey([]byte(stdout), "descendants", &got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
		}
		lines := strings.Split(strings.TrimSuffix(tt.text, "\n"), "\n")
		if len(got) != len(lines) {
			t.Fatalf("%s %s: json has %d rows, want %d:\n%s", tt.style, tt.file, len(got), len(lines), stdout)
		}
		for k, r := range got {
			f := strings.Split(lines[k], "\t")
			see := strings.TrimPrefix(f[11], "see ")
			want := []string{f[0], fmt.Sprint(f[1] == "+"), f[2], f[3], f[4], f[5], f[6], see}
			var seeNumber any
			if ref, ok := r["see"].(map[string]any); ok {
				seeNumber = ref["number"]
			}
			have := []string{text(r["number"]), fmt.Sprint(r["carried_forward"]), text(r["child_numeral"]), text(r["parent"]),
				text(r["family"]), text(r["generation"]), text(r["xref"]), text(seeNumber)}
			if !reflect.DeepEqual(have, want) {
				t.Errorf("%s %s: json row %d = %v, want %v", tt.style, tt.file, k, have, want)
			}
			// Every cell that is empty in text is null, not "", in JSON.
			for _, c := range []struct {
				key, cell string
			}{{"number", f[0]}, {"child_numeral", f[2]}, {"parent", f[3]}, {"family", f[4]}, {"see", see}} {
				if v, ok := r[c.key]; !ok || (c.cell == "") != (v == nil) {
					t.Errorf("%s %s: json row %d %s = %#v, want null exactly when the text is empty (%q)", tt.style, tt.file, k, c.key, v, c.cell)
				}
			}
		}
	}
}

// text is a JSON value as descendants --number writes it in text: null as
// "", a number in decimal.
func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// TestDescendantsNumberSamePeople checks that --number lists the person
// given, then the same descendants as descendants without it, at the same
// generations.
func TestDescendantsNumberSamePeople(t *testing.T) {
	type person struct {
		XRef       string `json:"xref"`
		Generation int    `json:"generation"`
		See        any    `json:"see"`
	}
	people := func(args ...string) []person {
		_, stdout, _ := run(t, append([]string{"descendants", "--format", "json"}, args...)...)
		var got []person
		if err := unmarshalKey([]byte(stdout), "descendants", &got); err != nil {
			t.Fatalf("%v: stdout is not JSON: %v\n%s", args, err, stdout)
		}
		got = slices.DeleteFunc(got, func(p person) bool { return p.See != nil })
		slices.SortFunc(got, func(a, b person) int { return strings.Compare(a.XRef, b.XRef) })
		return got
	}
	for _, tt := range []struct{ file, xref string }{{register, "@I1@"}, {chartDescendantsCollapse, "@I1@"}, {registerDoubled, "@I1@"}, {lineage, "@I8@"}, {pedigree, "@I4@"}} {
		for _, flags := range [][]string{nil, {"--all-links"}, {"--generations", "1"}} {
			args := append(slices.Clone(flags), tt.file, tt.xref)
			want := append(people(args...), person{XRef: tt.xref})
			slices.SortFunc(want, func(a, b person) int { return strings.Compare(a.XRef, b.XRef) })
			if got := people(append([]string{"--number", "ngsq"}, args...)...); !reflect.DeepEqual(got, want) {
				t.Errorf("%v: --number ngsq lists %v, want %v", args, got, want)
			}
		}
	}
}

// TestDescendantsNumberUsage checks --number's usage error and that the help
// states both styles.
func TestDescendantsNumberUsage(t *testing.T) {
	code, stdout, stderr := run(t, "descendants", "--number", "henry", register, "@I1@")
	if code != ExitUsage || stdout != "" || !strings.Contains(stderr, `invalid --number "henry": want register or ngsq`) {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	_, help, _ := run(t, "descendants", "--help")
	if !strings.Contains(help, descendantNumberRule) {
		t.Errorf("help does not state the numbering rule:\n%s", help)
	}
}

func TestRomanNumeral(t *testing.T) {
	for n, want := range map[int]string{1: "i", 2: "ii", 3: "iii", 4: "iv", 9: "ix", 14: "xiv", 40: "xl", 1990: "mcmxc"} {
		if got := romanNumeral(n); got != want {
			t.Errorf("romanNumeral(%d) = %q, want %q", n, got, want)
		}
	}
}
