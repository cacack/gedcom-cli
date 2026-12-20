package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// chartDescendants is a made-up file of Abe (@I1@) and Bea (@I2@) and their
// children, listed out of birth order: Fay (@I4@, 1928), Carl (@I3@, 1925),
// Olga (@I14@, adopted) and Lou (@I5@). Carl married Dora (@I6@; Gail @I9@
// and Hugo @I10@) and then Edna (@I7@; Ivan @I11@); Fay married Gus (@I8@;
// Kurt @I13@, no birth, and Jill @I12@). Gail and Mark (@I15@) have Nina
// (@I16@); Ivan's family @F6@ has no other partner and a child, Pia (@I17@).
const chartDescendants = "testdata/chart-descendants.ged"

// chartDescendantsCollapse is a made-up file of a cousin marriage: Hal
// (@I1@) and Ida's (@I2@) children Dan (@I3@) and Gina (@I4@) have Bob (@I7@)
// and Cora (@I8@), who marry and have Ann (@I9@).
const chartDescendantsCollapse = "testdata/chart-descendants-collapse.ged"

// descRect is a box of a descendant chart: its id, xref and rectangle.
type descRect struct {
	id, xref, markup string
	x, y, w, h       float64
}

// descRects are the boxes of an SVG descendant chart, by id.
func descRects(t *testing.T, svg string) map[string]descRect {
	t.Helper()
	rects := map[string]descRect{}
	re := regexp.MustCompile(`(?s)<g id="([^"]+)">\n<title>([^<]*)</title>\n<rect x="([-\d.]+)" y="([-\d.]+)" width="([\d.]+)" height="([\d.]+)"(.*?)</g>`)
	for _, m := range re.FindAllStringSubmatch(svg, -1) {
		f := func(s string) float64 {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		rects[m[1]] = descRect{id: m[1], xref: m[2], markup: m[7], x: f(m[3]), y: f(m[4]), w: f(m[5]), h: f(m[6])}
	}
	return rects
}

// descPaths are the d attributes of the chart's connectors of class.
func descPaths(svg, class string) []string {
	var paths []string
	for _, m := range regexp.MustCompile(`<path class="`+class+`" d="([^"]+)"`).FindAllStringSubmatch(svg, -1) {
		paths = append(paths, m[1])
	}
	return paths
}

// byXRef is the box of xref, which must be drawn once.
func byXRef(t *testing.T, rects map[string]descRect, xref string) descRect {
	t.Helper()
	var found []descRect
	for _, r := range rects {
		if r.xref == xref {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s drawn %d times, want once", xref, len(found))
	}
	return found[0]
}

func TestChartDescendantsSVG(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.svg")
	code, stdout, stderr := run(t, "chart", "descendants", chartDescendants, "@I1@", "-o", out)
	if code != ExitOK || stdout != "" || stderr != "" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	svg := string(data)
	rects := descRects(t, svg)
	if len(rects) != 16 {
		t.Fatalf("%d boxes, want 16 (all but the adopted Olga):\n%s", len(rects), svg)
	}
	if strings.Contains(svg, "@I14@") {
		t.Errorf("the adopted Olga is drawn without --all-links")
	}

	// Each generation, spouses included, is a row of its own.
	rows := [][]string{
		{"@I1@", "@I2@"},
		{"@I3@", "@I6@", "@I7@", "@I4@", "@I8@", "@I5@"},
		{"@I9@", "@I15@", "@I10@", "@I11@", "@I13@", "@I12@"},
		{"@I16@", "@I17@"},
	}
	var prevY float64
	for k, row := range rows {
		y := byXRef(t, rects, row[0]).y
		if k > 0 && y <= prevY {
			t.Errorf("row %d at y %g, not below row %d at %g", k, y, k-1, prevY)
		}
		for _, xref := range row {
			if r := byXRef(t, rects, xref); r.y != y {
				t.Errorf("%s at y %g, want row %d at %g", xref, r.y, k, y)
			}
		}
		prevY = y
	}

	// Children in birth order, numbered as in d'Aboville; Kurt, with no birth
	// date, keeps his place before Jill.
	for no, xref := range map[string]string{"1": "@I1@", "1.1": "@I3@", "1.2": "@I4@", "1.3": "@I5@", "1.1.1": "@I9@", "1.1.2": "@I10@", "1.1.3": "@I11@", "1.2.1": "@I13@", "1.2.2": "@I12@", "1.1.1.1": "@I16@", "1.1.3.1": "@I17@"} {
		if r, ok := rects["box-"+no]; !ok || r.xref != xref {
			t.Errorf("box %s is %+v, want %s", no, r, xref)
		}
	}
	for _, order := range [][]string{{"@I3@", "@I4@", "@I5@"}, {"@I9@", "@I10@"}, {"@I13@", "@I12@"}} {
		for k := 1; k < len(order); k++ {
			if byXRef(t, rects, order[k-1]).x >= byXRef(t, rects, order[k]).x {
				t.Errorf("%s is not left of %s", order[k-1], order[k])
			}
		}
	}

	// A spouse sits right of the descendant: Bea beside Abe, and Carl's two
	// wives right of him, Dora first.
	right := func(a, b string) float64 {
		ra, rb := byXRef(t, rects, a), byXRef(t, rects, b)
		return rb.x - (ra.x + ra.w)
	}
	if gap := right("@I1@", "@I2@"); gap <= 0 || gap > 30 {
		t.Errorf("Bea is %g right of Abe, want beside him", gap)
	}
	if right("@I3@", "@I6@") <= 0 || right("@I6@", "@I7@") <= 0 {
		t.Errorf("Carl's wives are not to his right, Dora first")
	}
	// Each marriage's children are under that marriage: Dora's left of
	// her right edge, Edna's right of Dora.
	dora, edna := byXRef(t, rects, "@I6@"), byXRef(t, rects, "@I7@")
	if ivan := byXRef(t, rects, "@I11@"); ivan.x < dora.x+dora.w || ivan.x+ivan.w > edna.x+edna.w {
		t.Errorf("Ivan at %g, not under Edna's marriage (Dora ends %g, Edna %g)", ivan.x, dora.x+dora.w, edna.x+edna.w)
	}
	if hugo := byXRef(t, rects, "@I10@"); hugo.x+hugo.w > edna.x {
		t.Errorf("Hugo at %g, not under Dora's marriage", hugo.x)
	}

	// Connectors are horizontal and vertical only.
	for _, class := range []string{"marriage", "drop", "siblings", "child"} {
		paths := descPaths(svg, class)
		if len(paths) == 0 {
			t.Errorf("no %s connectors", class)
		}
		for _, d := range paths {
			if !regexp.MustCompile(`^M[-\d.]+ [-\d.]+([HV][-\d.]+)+$`).MatchString(d) {
				t.Errorf("%s connector %q is not squared", class, d)
			}
		}
	}
	// Two marriages above a row of their own: Abe's, Carl's to Dora, Fay's
	// and Gail's beside the boxes, Carl's to Edna above them.
	if n := len(descPaths(svg, "marriage")); n != 5 {
		t.Errorf("%d marriage bars, want 5", n)
	}

	assertNoOverlaps(t, svg, rects)

	// Without -o the chart goes to stdout.
	if _, stdout, _ := run(t, "chart", "descendants", chartDescendants, "I1"); stdout != svg {
		t.Errorf("stdout differs from -o")
	}
}

// assertNoOverlaps fails when two boxes overlap or two sibling bars at one
// height do.
func assertNoOverlaps(t *testing.T, svg string, rects map[string]descRect) {
	t.Helper()
	var all []descRect
	for _, r := range rects {
		all = append(all, r)
	}
	for i := range all {
		for _, b := range all[i+1:] {
			a := all[i]
			if a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h {
				t.Errorf("boxes %s and %s overlap", a.id, b.id)
			}
		}
	}
	type bar struct{ y, lo, hi float64 }
	var bars []bar
	for _, d := range descPaths(svg, "siblings") {
		var b bar
		if _, err := fmt.Sscanf(d, "M%g %gH%g", &b.lo, &b.y, &b.hi); err != nil {
			t.Fatalf("sibling bar %q: %v", d, err)
		}
		bars = append(bars, b)
	}
	for i := range bars {
		for _, b := range bars[i+1:] {
			a := bars[i]
			if a.y == b.y && a.lo <= b.hi && b.lo <= a.hi {
				t.Errorf("sibling bars %+v and %+v overlap", a, b)
			}
		}
	}
}

// TestChartDescendantsRenders converts the chart to PDF with rsvg-convert
// when it is installed: it must report nothing.
func TestChartDescendantsRenders(t *testing.T) {
	rsvg, err := exec.LookPath("rsvg-convert")
	if err != nil {
		t.Skip("rsvg-convert is not installed")
	}
	for _, file := range []string{chartDescendants, chartDescendantsCollapse} {
		_, svg, _ := run(t, "chart", "descendants", file, "@I1@")
		var pdf, errOut bytes.Buffer
		render := exec.Command(rsvg, "-f", "pdf")
		render.Stdin, render.Stdout, render.Stderr = strings.NewReader(svg), &pdf, &errOut
		if err := render.Run(); err != nil || errOut.Len() > 0 || !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF")) {
			t.Errorf("%s: rsvg-convert: %v, stderr = %q", file, err, errOut.String())
		}
	}
}

func TestChartDescendantsGenerations(t *testing.T) {
	_, svg, _ := run(t, "chart", "descendants", "--generations", "2", chartDescendants, "@I1@")
	rects := descRects(t, svg)
	byXRef(t, rects, "@I12@")
	byXRef(t, rects, "@I15@") // a grandchild's spouse is drawn
	for _, xref := range []string{"@I16@", "@I17@"} {
		if strings.Contains(svg, "<title>"+xref+"</title>") {
			t.Errorf("--generations 2 draws the great-grandchild %s", xref)
		}
	}
}

func TestChartDescendantsAllLinks(t *testing.T) {
	_, svg, _ := run(t, "chart", "descendants", "--all-links", chartDescendants, "@I1@")
	rects := descRects(t, svg)
	// Olga, born 1935, comes after Lou.
	if r := rects["box-1.4"]; r.xref != "@I14@" {
		t.Errorf("box 1.4 is %+v, want the adopted Olga", r)
	}
}

// TestChartDescendantsMatchesDescendants checks that the chart, which picks
// birth children family by family, charts the same people as descendants,
// which wraps gedcom-go's walk.
func TestChartDescendantsMatchesDescendants(t *testing.T) {
	xrefs := func(args ...string) []string {
		t.Helper()
		code, stdout, stderr := run(t, args...)
		if code != ExitOK || stderr != "" {
			t.Fatalf("%v: exit = %d, stderr = %q", args, code, stderr)
		}
		var rows []struct {
			XRef string `json:"xref"`
			See  any    `json:"see"`
		}
		// chart descendants lists its rows as "boxes", descendants under its name.
		key := "descendants"
		if args[0] == "chart" {
			key = "boxes"
		}
		if err := unmarshalKey([]byte(stdout), key, &rows); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		var got []string
		for _, r := range rows {
			if r.See == nil {
				got = append(got, r.XRef)
			}
		}
		slices.Sort(got)
		return got
	}
	for _, tt := range []struct{ file, xref string }{
		{chartDescendants, "@I1@"}, {chartDescendantsCollapse, "@I1@"}, {pedigree, "@I3@"}, {pedigree, "@I4@"},
	} {
		for _, flags := range [][]string{nil, {"--all-links"}} {
			chart := xrefs(append(append([]string{"chart", "descendants", "--format", "json"}, flags...), tt.file, tt.xref)...)
			walk := xrefs(append(append([]string{"descendants", "--format", "json"}, flags...), tt.file, tt.xref)...)
			want := append([]string{tt.xref}, walk...)
			slices.Sort(want)
			if !slices.Equal(chart, want) {
				t.Errorf("%s %s %v: chart draws %v, descendants lists %v", tt.file, tt.xref, flags, chart, want)
			}
		}
	}
}

func TestChartDescendantsCollapse(t *testing.T) {
	_, svg, _ := run(t, "chart", "descendants", chartDescendantsCollapse, "@I1@")
	rects := descRects(t, svg)
	full := map[string]string{"@I7@": "box-1.1.1", "@I8@": "box-1.2.1", "@I9@": "box-1.1.1.1"}
	for xref, id := range full {
		if r := rects[id]; r.xref != xref || strings.Contains(r.markup, "stroke-dasharray") {
			t.Errorf("%s is %+v, want %s in full", id, r, xref)
		}
	}
	// Each is drawn in full once and elsewhere refers to that place: Cora as
	// Bob's wife, Bob as Cora's husband, and Ann under Cora.
	for id, want := range map[string]struct{ xref, see string }{
		"spouse-1.1.1-1": {"@I8@", "1.2.1"},
		"spouse-1.2.1-1": {"@I7@", "1.1.1"},
		"box-1.2.1.1":    {"@I9@", "1.1.1.1"},
	} {
		r := rects[id]
		if r.xref != want.xref || !strings.Contains(r.markup, ">see "+want.see+"<") || !strings.Contains(r.markup, "stroke-dasharray") || strings.Contains(r.markup, ">19") {
			t.Errorf("%s is %+v, want %s referring to %s", id, r, want.xref, want.see)
		}
	}
	assertNoOverlaps(t, svg, rects)
}

func TestChartDescendantsJSON(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "descendants", "--format", "json", chartDescendantsCollapse, "I1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var places []descNode
	if err := unmarshalKey([]byte(stdout), "boxes", &places); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	var nos []string
	for _, p := range places {
		nos = append(nos, p.No)
	}
	if want := "1 1.1 1.1.1 1.1.1.1 1.2 1.2.1 1.2.1.1"; strings.Join(nos, " ") != want {
		t.Fatalf("places %v, want %s", nos, want)
	}
	if p := places[2]; p.XRef != "@I7@" || p.Generation != 2 || p.Birth != "1960" || p.Death != "2020" || p.See != nil ||
		len(p.Families) != 1 || p.Families[0].XRef != "@F4@" || p.Families[0].Spouse.XRef != "@I8@" || p.Families[0].Spouse.See.Daboville != "1.2.1" ||
		strings.Join(p.Families[0].Children, " ") != "@I9@" {
		t.Errorf("place 1.1.1 = %+v", p)
	}
	if p := places[6]; p.XRef != "@I9@" || p.See == nil || p.See.Daboville != "1.1.1.1" || p.Birth != "" || len(p.Families) != 0 {
		t.Errorf("place 1.2.1.1 = %+v, want a reference to 1.1.1.1", p)
	}
	if !strings.Contains(stdout, `"spouse": {`) || !strings.Contains(stdout, `"families": []`) {
		t.Errorf("JSON lacks a spouse or an empty families:\n%s", stdout)
	}
}

func TestChartDescendantsRedactLiving(t *testing.T) {
	_, svg, _ := run(t, "--redact-living", "--reference-year", referenceYear, "chart", "descendants", chartDescendantsCollapse, "@I1@")
	box := descRects(t, svg)["box-1.1.1.1"]
	if box.xref != "@I9@" || !strings.Contains(box.markup, `font-weight="bold">Living</text>`) || strings.Contains(box.markup, "Ann") || strings.Contains(box.markup, "1990") {
		t.Errorf("Ann's box is not redacted:\n%s", box.markup)
	}
	if !strings.Contains(svg, ">Bob /Example/<") {
		t.Errorf("Bob, not living, is redacted:\n%s", svg)
	}
}

func TestChartDescendantsHelp(t *testing.T) {
	_, stdout, _ := run(t, "chart", "descendants", "--help")
	for _, want := range []string{"--generations", "--all-links", "-o, --output", "rsvg-convert -f pdf"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestChartDescendantsErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"negative generations", []string{"chart", "descendants", "--generations", "-1", chartDescendants, "I1"}, ExitUsage},
		{"one argument", []string{"chart", "descendants", chartDescendants}, ExitUsage},
		{"no such record", []string{"chart", "descendants", chartDescendants, "I99"}, ExitError},
		{"a family", []string{"chart", "descendants", chartDescendants, "F1"}, ExitError},
		{"output is input", []string{"chart", "descendants", chartDescendants, "I1", "-o", chartDescendants}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := run(t, tt.args...); code != tt.code || stderr == "" {
				t.Errorf("exit = %d, stderr = %q, want exit %d and a message", code, stderr, tt.code)
			}
		})
	}
}
