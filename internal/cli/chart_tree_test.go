package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	if len(got.Families) != 4 || got.Families[1].XRef != "@F2@" || got.Families[1].Generation != -1 || strings.Join(got.Families[1].Children, " ") != "@I5@" {
		t.Errorf("families = %+v", got.Families)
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
	if got.Home != "@I1@" || got.People[0].Generation != 0 || got.People[6].Generation != 3 {
		t.Errorf("home %q, people %+v", got.Home, got.People)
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
