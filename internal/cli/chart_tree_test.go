package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/cacack/gedcom-go/v3/gedcom"
)

// chartTree is a made-up file of four generations: grandparents Abe and Bea
// (@I1@, @I2@), their son Carl (@I3@) and his wife Dora (@I4@), their son Eli
// (@I5@) and his wife Fay (@I6@), and their son Gil (@I7@). Hana (@I8@, born
// 1941) and her son Ivo (@I9@, born 1968) are not connected to them.
const chartTree = "testdata/chart-tree.ged"

func TestChartTreeDOT(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "tree", chartTree, "--home", "I5")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"digraph tree {\n",
		"newrank=true;",
		"splines=polyline;",
		`{ rank=same; "generation -2 people"; "@I1@"; "@I2@"; }`,
		`{ rank=same; "generation -2 families"; "@F1@"; }`,
		`{ rank=same; "generation 0 people"; "@I5@"; "@I6@"; "@I8@"; }`,
		`{ rank=same; "generation 1 people"; "@I7@"; "@I9@"; }`,
		`label="Generation -2 · born c. 1880–1884"`,
		`label="Generation 1 · born c. 1968–1970"`,
		`"@I1@" [label="Abe /Example/\n1880–1950", fillcolor="#cfe2f3"];`,
		`"@I7@" [label="Gil /Example/\n1970–", fillcolor="#cfe2f3"];`,
		`"@I2@" [label="Bea /Example/\n1884–1960", fillcolor="#f4cccc"];`,
		// The children hang from the family point, not from a partner.
		"\"@I3@\" -> \"@F2@\";\n  \"@I4@\" -> \"@F2@\";\n  \"@F2@\" -> \"@I5@\";\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	for _, partner := range []string{"@I3@", "@I4@"} {
		if strings.Contains(stdout, `"`+partner+`" -> "@I5@"`) {
			t.Errorf("child @I5@ is joined to partner %s directly:\n%s", partner, stdout)
		}
	}

	out := filepath.Join(t.TempDir(), "tree.dot")
	code, toFile, stderr := run(t, "chart", "tree", chartTree, "--home", "I5", "-o", out)
	if code != ExitOK || toFile != "" || stderr != "" {
		t.Fatalf("-o: exit = %d, stdout = %q, stderr = %q", code, toFile, stderr)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != stdout {
		t.Errorf("-o wrote %q (%v), want what stdout had", got, err)
	}
}

// TestChartTreeRenders renders the chart with Graphviz when it is installed:
// dot must report nothing, each generation's boxes must share a height, and
// the four generations must be at four heights in order.
func TestChartTreeRenders(t *testing.T) {
	dot, err := exec.LookPath("dot")
	if err != nil {
		t.Skip("Graphviz dot is not installed")
	}
	_, graph, _ := run(t, "chart", "tree", chartTree, "--home", "@I5@")
	var svg, errOut bytes.Buffer
	render := exec.Command(dot, "-Tsvg")
	render.Stdin, render.Stdout, render.Stderr = strings.NewReader(graph), &svg, &errOut
	if err := render.Run(); err != nil || errOut.Len() > 0 {
		t.Fatalf("dot: %v, stderr = %q", err, errOut.String())
	}
	// Each box's first line of text, after the node's title.
	heights := map[string]string{}
	for _, m := range regexp.MustCompile(`<title>(@I\d+@)</title>\n<path[^\n]*\n<text[^>]* y="([-\d.]+)"`).FindAllStringSubmatch(svg.String(), -1) {
		heights[m[1]] = m[2]
	}
	rows := [][]string{{"@I1@", "@I2@"}, {"@I3@", "@I4@"}, {"@I5@", "@I6@", "@I8@"}, {"@I7@", "@I9@"}}
	var last float64
	for n, row := range rows {
		for _, xref := range row {
			if heights[xref] == "" || heights[xref] != heights[row[0]] {
				t.Fatalf("%s at height %q, %s at %q: want one row\n%s", xref, heights[xref], row[0], heights[row[0]], svg.String())
			}
		}
		var y float64
		if err := json.Unmarshal([]byte(heights[row[0]]), &y); err != nil {
			t.Fatal(err)
		}
		if n > 0 && y <= last {
			t.Errorf("generation of %s at %v, not below the one before at %v", row[0], y, last)
		}
		last = y
	}
}

func TestChartTreeJSON(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "tree", "--format", "json", chartTree, "--home", "I5")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got treeReport
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	gens := map[string]int{}
	for _, p := range got.People {
		gens[p.XRef] = p.Generation
	}
	// Hana and Ivo, not connected, are on the rows of their birth years.
	want := map[string]int{"@I1@": -2, "@I2@": -2, "@I3@": -1, "@I4@": -1, "@I5@": 0, "@I6@": 0, "@I7@": 1, "@I8@": 0, "@I9@": 1}
	for xref, g := range want {
		if gens[xref] != g {
			t.Errorf("%s in generation %d, want %d", xref, gens[xref], g)
		}
	}
	if got.Home != "@I5@" || len(got.Generations) != 4 || got.Generations[0].Generation != -2 || *got.Generations[0].BornFrom != 1880 || *got.Generations[0].BornTo != 1884 {
		t.Errorf("home %q, generations %+v", got.Home, got.Generations)
	}
	wantFams := []treeFamilyJSON{
		{XRef: "@F1@", Generation: -2, Partners: []string{"@I1@", "@I2@"}, Children: []string{"@I3@"}},
		{XRef: "@F2@", Generation: -1, Partners: []string{"@I3@", "@I4@"}, Children: []string{"@I5@"}},
		{XRef: "@F3@", Generation: 0, Partners: []string{"@I5@", "@I6@"}, Children: []string{"@I7@"}},
		{XRef: "@F4@", Generation: 0, Partners: []string{"@I8@"}, Children: []string{"@I9@"}},
	}
	if !reflect.DeepEqual(got.Families, wantFams) {
		t.Errorf("families = %+v, want %+v", got.Families, wantFams)
	}
	if got.Conflicts == nil || len(got.Conflicts) != 0 {
		t.Errorf("conflicts = %#v, want []", got.Conflicts)
	}
}

// Without --home, generation 0 is the first individual in the file.
func TestChartTreeDefaultHome(t *testing.T) {
	_, stdout, _ := run(t, "chart", "tree", "--format", "json", chartTree)
	var got treeReport
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	gens := map[string]int{}
	for _, p := range got.People {
		gens[p.XRef] = p.Generation
	}
	// Abe (@I1@) is generation 0, so his great-grandson Gil (@I7@) is 3.
	if got.Home != "@I1@" || gens["@I1@"] != 0 || gens["@I7@"] != 3 {
		t.Errorf("home %q, people %+v", got.Home, got.People)
	}
}

// TestChartTreeAlign covers the alignment of unconnected groups: a negative
// shift, a tie between two rows (the upper one wins), and a group with no
// birth years, which keeps its own numbering from 0.
func TestChartTreeAlign(t *testing.T) {
	// Home Ann (@I1@, 1950) is the daughter of Ben (@I2@, 1920). Cy (@I3@,
	// 1890) and his son Del (@I4@, 1922) are one unconnected group; Eve
	// (@I5@) and her son Fin (@I6@), with no dates, another; Gus (@I7@, 1935)
	// alone a third, equally far from 1920 and 1950.
	ged := `0 HEAD
1 GEDC
2 VERS 5.5.1
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Ann /Example/
1 BIRT
2 DATE 1950
1 FAMC @F1@
0 @I2@ INDI
1 NAME Ben /Example/
1 BIRT
2 DATE 1920
1 FAMS @F1@
0 @I3@ INDI
1 NAME Cy /Sample/
1 BIRT
2 DATE 1890
1 FAMS @F2@
0 @I4@ INDI
1 NAME Del /Sample/
1 BIRT
2 DATE 1922
1 FAMC @F2@
0 @I5@ INDI
1 NAME Eve /Other/
1 FAMS @F3@
0 @I6@ INDI
1 NAME Fin /Other/
1 FAMC @F3@
0 @I7@ INDI
1 NAME Gus /Placeholder/
1 BIRT
2 DATE 1935
0 @F1@ FAM
1 HUSB @I2@
1 CHIL @I1@
0 @F2@ FAM
1 HUSB @I3@
1 CHIL @I4@
0 @F3@ FAM
1 WIFE @I5@
1 CHIL @I6@
0 TRLR
`
	file := filepath.Join(t.TempDir(), "align.ged")
	if err := os.WriteFile(file, []byte(ged), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "chart", "tree", "--format", "json", file, "--home", "I1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got treeReport
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	gens := map[string]int{}
	for _, p := range got.People {
		gens[p.XRef] = p.Generation
	}
	// Cy is nearest row -1 (shift -1), Del row -1 too (shift -2); the median
	// shift by nearest rank is -2.
	want := map[string]int{"@I1@": 0, "@I2@": -1, "@I3@": -2, "@I4@": -1, "@I5@": 0, "@I6@": 1, "@I7@": -1}
	if !reflect.DeepEqual(gens, want) {
		t.Errorf("generations = %v, want %v", gens, want)
	}
}

func TestPercentile(t *testing.T) {
	tests := []struct {
		values []int
		p      float64
		want   int
	}{
		{[]int{7}, 0.5, 7},
		{[]int{4, 1, 3, 2}, 0.5, 2},
		{[]int{4, 1, 3, 2}, 0.1, 1},
		{[]int{4, 1, 3, 2}, 0.9, 4},
		{[]int{-1, -3, -2}, 0.5, -2},
	}
	for _, tt := range tests {
		if got := percentile(slices.Clone(tt.values), tt.p); got != tt.want {
			t.Errorf("percentile(%v, %v) = %d, want %d", tt.values, tt.p, got, tt.want)
		}
	}
}

func TestEventYear(t *testing.T) {
	tests := []struct {
		date   string
		want   int
		wantOK bool
	}{
		{"", 0, false},
		{"(about the war)", 0, false},
		{"12 MAR 1901", 1901, true},
		{"ABT 1850", 1850, true},
		{"44 B.C.", -43, true},
	}
	for _, tt := range tests {
		var d *gedcom.Date
		if tt.date != "" {
			var err error
			if d, err = gedcom.ParseDate(tt.date); err != nil {
				t.Fatalf("ParseDate(%q): %v", tt.date, err)
			}
		}
		if got, ok := eventYear(d); got != tt.want || ok != tt.wantOK {
			t.Errorf("eventYear(%q) = %d, %v, want %d, %v", tt.date, got, ok, tt.want, tt.wantOK)
		}
	}
}

// Eli (@I5@) marries Flo (@I6@), his father's sister: both are drawn, and the
// marriage is named on stderr.
func TestChartTreeConflict(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "tree", "testdata/chart-tree-conflict.ged", "--home", "I5")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "gedcom: warning: @F3@ partner @I6@ is in generation -1, not 0\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	for _, want := range []string{`"@I5@" -> "@F3@";`, `"@I6@" -> "@F3@";`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

func TestChartTreeErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"bad splines", []string{"chart", "tree", chartTree, "--splines", "wavy"}, ExitUsage},
		{"no such home", []string{"chart", "tree", chartTree, "--home", "I99"}, ExitError},
		{"home not a person", []string{"chart", "tree", chartTree, "--home", "F1"}, ExitError},
		{"output is input", []string{"chart", "tree", chartTree, "-o", chartTree}, ExitUsage},
		{"unknown chart", []string{"chart", "fan-shaped", chartTree}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := run(t, tt.args...); code != tt.code {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.code, stderr)
			}
		})
	}
}

func TestChartTreeHelp(t *testing.T) {
	_, stdout, _ := run(t, "chart", "tree", "--help")
	for _, want := range []string{"partners are in the same generation, parents one above", "generation 0 is the first individual in the file"} {
		if !strings.Contains(strings.Join(strings.Fields(stdout), " "), want) {
			t.Errorf("help lacks %q:\n%s", want, stdout)
		}
	}
}
