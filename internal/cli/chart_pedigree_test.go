package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// chartPedigree is a made-up file of six generations, its xrefs numbered as
// in an Ahnentafel from @I1@: four full generations, then the parents and
// grandparents of @I8@ and of @I13@ only. Fathers' families (@Fn@ for child
// n) carry a marriage unless n%3 == 2; a person has no birthplace when
// n%5 == 0, no death when n%7 == 0, and a death place when n is odd.
const chartPedigree = "testdata/chart-pedigree.ged"

// chartPedigreeCollapse is a made-up file of a cousin marriage: Ann (@I1@,
// presumed living) is the child of Bob (@I2@) and Cora (@I3@), whose parents
// Dan (@I4@) and Gina (@I7@) are siblings, children of Hal (@I8@) and Ida
// (@I10@). Ann is also adopted by Step (@I9@).
const chartPedigreeCollapse = "testdata/chart-pedigree-collapse.ged"

// pedigreeBoxes maps each box number of an SVG chart to the box's markup.
func pedigreeBoxes(t *testing.T, svg string) map[string]string {
	t.Helper()
	boxes := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)<g id="box-(\d+)">(.*?)</g>`).FindAllStringSubmatch(svg, -1) {
		boxes[m[1]] = m[2]
	}
	return boxes
}

func TestChartPedigreeSVG(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.svg")
	code, stdout, stderr := run(t, "chart", "pedigree", chartPedigree, "@I1@", "-o", out)
	if code != ExitOK || stdout != "" || stderr != "" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	svg, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	boxes := pedigreeBoxes(t, string(svg))
	if len(boxes) != 15 {
		t.Fatalf("%d boxes, want 15:\n%s", len(boxes), svg)
	}
	// The person, 2 parents, 4 grandparents and 8 great-grandparents, each
	// generation in a column of its own.
	xOf := regexp.MustCompile(`<rect x="([\d.]+)"`)
	for _, col := range [][]string{{"1"}, {"2", "3"}, {"4", "5", "6", "7"}, {"8", "9", "10", "11", "12", "13", "14", "15"}} {
		for _, no := range col {
			want, got := xOf.FindStringSubmatch(boxes[col[0]]), xOf.FindStringSubmatch(boxes[no])
			if got == nil || got[1] != want[1] {
				t.Errorf("box %d at x %v, box %s at %v: want one column", len(col), got, col[0], want)
			}
		}
	}
	if !strings.Contains(boxes["1"], "<title>@I1@</title>") || !strings.Contains(boxes["15"], "<title>@I15@</title>") {
		t.Errorf("boxes 1 and 15 are not @I1@ and @I15@:\n%s", svg)
	}
	for no, want := range map[string][]string{
		"1":  {">Abe /Example/<", ">b. 1989, Town1, Example County<"},
		"2":  {">d. 2015<", ">m. 1970, Church1<"},
		"5":  {">b. 1932<", ">d. 1987, Deathplace5<"},
		"10": {">b. 1905<", ">d. 1960<"},
	} {
		for _, w := range want {
			if !strings.Contains(boxes[no], w) {
				t.Errorf("box %s lacks %q:\n%s", no, w, boxes[no])
			}
		}
	}
	// What the file does not hold has no line: no death for @I7@ or @I1@,
	// no marriage on a mother's box or for @F2@.
	for no, absent := range map[string]string{"1": ">d. ", "7": ">d. ", "3": ">m. ", "4": ">m. "} {
		if strings.Contains(boxes[no], absent) {
			t.Errorf("box %s has a %q line:\n%s", no, absent, boxes[no])
		}
	}

	// Without -o the chart goes to stdout.
	if _, stdout, _ := run(t, "chart", "pedigree", chartPedigree, "I1"); stdout != string(svg) {
		t.Errorf("stdout differs from -o")
	}
}

// TestChartPedigreeRenders converts the chart to PDF with rsvg-convert when it
// is installed: it must report nothing.
func TestChartPedigreeRenders(t *testing.T) {
	rsvg, err := exec.LookPath("rsvg-convert")
	if err != nil {
		t.Skip("rsvg-convert is not installed")
	}
	for _, file := range []string{chartPedigree, chartPedigreeCollapse} {
		_, svg, _ := run(t, "chart", "pedigree", file, "@I1@")
		var pdf, errOut bytes.Buffer
		render := exec.Command(rsvg, "-f", "pdf")
		render.Stdin, render.Stdout, render.Stderr = strings.NewReader(svg), &pdf, &errOut
		if err := render.Run(); err != nil || errOut.Len() > 0 || !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF")) {
			t.Errorf("%s: rsvg-convert: %v, stderr = %q", file, err, errOut.String())
		}
	}
}

func TestChartPedigreeContinued(t *testing.T) {
	_, stdout, _ := run(t, "chart", "pedigree", chartPedigree, "@I1@")
	boxes := pedigreeBoxes(t, stdout)
	for no, chart := range map[string]string{"8": "2", "13": "3"} {
		if !strings.Contains(boxes[no], ">continued on chart "+chart+"<") {
			t.Errorf("box %s is not continued on chart %s:\n%s", no, chart, boxes[no])
		}
	}
	for no, box := range boxes {
		if no != "8" && no != "13" && strings.Contains(box, "continued") {
			t.Errorf("box %s, with no parents in the file, is continued:\n%s", no, box)
		}
	}

	dir := t.TempDir()
	code, listed, stderr := run(t, "chart", "pedigree", "--continuations", chartPedigree, "@I1@", "-o", dir)
	var want []string
	for _, n := range []string{"1", "2", "3"} {
		want = append(want, filepath.Join(dir, "pedigree-"+n+".svg"))
	}
	if code != ExitOK || stderr != "" || listed != strings.Join(want, "\n")+"\n" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, listed, stderr)
	}
	first, _ := os.ReadFile(want[0])
	if string(first) != stdout {
		t.Errorf("chart 1 differs from the chart without --continuations")
	}
	for n, from := range map[int]struct{ no, xref, father string }{1: {"8", "@I8@", "@I16@"}, 2: {"13", "@I13@", "@I26@"}} {
		svg, err := os.ReadFile(want[n])
		if err != nil {
			t.Fatal(err)
		}
		boxes := pedigreeBoxes(t, string(svg))
		if !strings.Contains(boxes["1"], "<title>"+from.xref+"</title>") || !strings.Contains(boxes["1"], ">from chart 1, no. "+from.no+"<") || !strings.Contains(boxes["2"], "<title>"+from.father+"</title>") {
			t.Errorf("chart %d does not continue chart 1, no. %s:\n%s", n+1, from.no, svg)
		}
		if strings.Contains(string(svg), "continued on") {
			t.Errorf("chart %d is continued, with no ancestors left:\n%s", n+1, svg)
		}
	}

	// -o not naming a directory is a prefix, less any .svg.
	prefix := filepath.Join(dir, "smith.svg")
	// At four generations beyond @I1@, @I16@, @I17@, @I26@ and @I27@ are continued.
	var smiths string
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		smiths += filepath.Join(dir, "smith-"+n+".svg") + "\n"
	}
	if code, listed, _ := run(t, "chart", "pedigree", "--continuations", "--generations", "4", chartPedigree, "@I1@", "-o", prefix); code != ExitOK || listed != smiths {
		t.Errorf("prefix: exit = %d, stdout = %q, want %q", code, listed, smiths)
	}

	// No chart may overwrite the input, whatever it is named.
	data, err := os.ReadFile(chartPedigree)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "in-2.svg")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, listed, _ := run(t, "chart", "pedigree", "--continuations", in, "@I1@", "-o", filepath.Join(dir, "in")); code != ExitUsage || listed != "" {
		t.Errorf("input as a chart: exit = %d, stdout = %q, want usage and nothing written", code, listed)
	}
}

func TestChartPedigreeJSON(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "pedigree", "--format", "json", "--continuations", chartPedigreeCollapse, "I1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var charts []pedigreeChart
	if err := json.Unmarshal([]byte(stdout), &charts); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(charts) != 1 || charts[0].From != nil {
		t.Fatalf("charts = %+v, want chart 1 only", charts)
	}
	byNo := map[int]*pedigreeBox{}
	var nos []int
	for _, b := range charts[0].Boxes {
		byNo[b.No] = b
		nos = append(nos, b.No)
	}
	// Hal and Ida are reached through Dan (8, 9) and again through Gina (14, 15).
	if want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 14, 15}; !slices.Equal(nos, want) {
		t.Fatalf("boxes %v, want %v", nos, want)
	}
	for no, see := range map[int]int{14: 8, 15: 9} {
		b := byNo[no]
		if b.See == nil || *b.See != (pedigreeRef{Chart: 1, No: see}) || b.XRef != byNo[see].XRef || b.Birth != "" {
			t.Errorf("box %d = %+v, want a reference to chart 1, no. %d", no, b, see)
		}
	}
	if b := byNo[8]; b.See != nil || b.Birth != "1900" || b.Death != "1970" {
		t.Errorf("box 8 = %+v, want Hal in full", b)
	}
	if b := byNo[2]; b.Marriage != "1990" || b.MarriagePlace != "Oldtown Church" || byNo[3].Marriage != "" {
		t.Errorf("marriage on %+v and %+v, want on the father's box", b, byNo[3])
	}
	if !byNo[1].Living || byNo[1].Birth != "12 MAR 1995" {
		t.Errorf("box 1 = %+v", byNo[1])
	}
}

func TestChartPedigreeCollapse(t *testing.T) {
	_, stdout, _ := run(t, "chart", "pedigree", chartPedigreeCollapse, "@I1@")
	boxes := pedigreeBoxes(t, stdout)
	for no, see := range map[string]string{"14": "8", "15": "9"} {
		if !strings.Contains(boxes[no], ">see chart 1, no. "+see+"<") || !strings.Contains(boxes[no], "stroke-dasharray") || strings.Contains(boxes[no], ">b. ") {
			t.Errorf("box %s does not refer to box %s:\n%s", no, see, boxes[no])
		}
	}
	// The adoptive father is not drawn.
	if strings.Contains(stdout, "@I9@") || strings.Contains(stdout, "Step /Other/") {
		t.Errorf("the adoptive father is drawn:\n%s", stdout)
	}
}

func TestChartPedigreeRedactLiving(t *testing.T) {
	_, stdout, _ := run(t, "--redact-living", "--reference-year", referenceYear, "chart", "pedigree", chartPedigreeCollapse, "@I1@")
	box := pedigreeBoxes(t, stdout)["1"]
	if !strings.Contains(box, `font-weight="bold">Living</text>`) || strings.Contains(box, "Ann") || strings.Contains(box, "1995") || strings.Contains(box, "Newtown") || strings.Contains(box, ">b. ") {
		t.Errorf("box 1 is not redacted:\n%s", box)
	}
	if !strings.Contains(stdout, ">Bob /Example/<") {
		t.Errorf("Bob, not living, is redacted:\n%s", stdout)
	}
}

func TestChartPedigreeErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"generations too few", []string{"chart", "pedigree", "--generations", "0", chartPedigree, "I1"}, ExitUsage},
		{"generations too many", []string{"chart", "pedigree", "--generations", "10", chartPedigree, "I1"}, ExitUsage},
		{"all, now continuations", []string{"chart", "pedigree", "--all", chartPedigree, "I1", "-o", t.TempDir()}, ExitUsage},
		{"continuations without -o", []string{"chart", "pedigree", "--continuations", chartPedigree, "I1"}, ExitUsage},
		{"continuations to stdout", []string{"chart", "pedigree", "--continuations", chartPedigree, "I1", "-o", "-"}, ExitUsage},
		{"continuations to a missing directory", []string{"chart", "pedigree", "--continuations", chartPedigree, "I1", "-o", filepath.Join(t.TempDir(), "charts") + "/"}, ExitUsage},
		{"one argument", []string{"chart", "pedigree", chartPedigree}, ExitUsage},
		{"no such record", []string{"chart", "pedigree", chartPedigree, "I99"}, ExitError},
		{"a family", []string{"chart", "pedigree", chartPedigree, "F1"}, ExitError},
		{"output is input", []string{"chart", "pedigree", chartPedigree, "I1", "-o", chartPedigree}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := run(t, tt.args...); code != tt.code || stderr == "" {
				t.Errorf("exit = %d, stderr = %q, want exit %d and a message", code, stderr, tt.code)
			}
		})
	}
}
