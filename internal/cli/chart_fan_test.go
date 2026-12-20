package cli

import (
	"bytes"
	"fmt"
	"html"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// fanSegmentsOf maps each segment number of an SVG fan chart to its markup.
func fanSegmentsOf(t *testing.T, svg string) map[int]string {
	t.Helper()
	segments := map[int]string{}
	for _, m := range regexp.MustCompile(`(?s)<g id="seg-(\d+)">(.*?)</g>`).FindAllStringSubmatch(svg, -1) {
		no, _ := strconv.Atoi(m[1])
		segments[no] = m[2]
	}
	return segments
}

// fanFile writes a made-up file of generations generations, its xrefs
// numbered as in an Ahnentafel from @I1@, each named name(n). The person
// numbered detached, when not 0, is in the file with their ancestors, but
// not linked to their child.
func fanFile(t *testing.T, generations, detached int, name func(int) string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("0 HEAD\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n")
	last := 1<<generations - 1
	for n := 1; n <= last; n++ {
		fmt.Fprintf(&b, "0 @I%d@ INDI\n1 NAME %s\n1 BIRT\n2 DATE %d\n1 DEAT\n2 DATE %d\n", n, name(n), 2000-25*bits.Len(uint(n)), 2060-25*bits.Len(uint(n)))
		if n > 1 && n != detached {
			fmt.Fprintf(&b, "1 FAMS @F%d@\n", n/2)
		}
		if 2*n <= last {
			fmt.Fprintf(&b, "1 FAMC @F%d@\n", n)
		}
	}
	for n := 1; 2*n <= last; n++ {
		fmt.Fprintf(&b, "0 @F%d@ FAM\n", n)
		for role, parent := range map[string]int{"HUSB": 2 * n, "WIFE": 2*n + 1} {
			if parent != detached {
				fmt.Fprintf(&b, "1 %s @I%d@\n", role, parent)
			}
		}
		fmt.Fprintf(&b, "1 CHIL @I%d@\n", n)
	}
	b.WriteString("0 TRLR\n")
	path := filepath.Join(t.TempDir(), "fan.ged")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// fanTextRE matches a line of a segment's text.
var fanTextRE = regexp.MustCompile(`<text transform="translate\(([-\d.]+) ([-\d.]+)\) rotate\(([-\d.]+)\)" y="[-\d.]+" font-size="([\d.]+)"[^>]*>([^<]*)</text>`)

// checkFanFits fails unless each line of text in svg, a chart of layout l,
// lies within its segment, taking a character's width as the layout does.
func checkFanFits(t *testing.T, svg string, l fanLayout) {
	t.Helper()
	const eps = 0.05
	for no, seg := range fanSegmentsOf(t, svg) {
		k := bits.Len(uint(no)) - 1
		in, out := l.radii(k)
		from, to := l.angles(no)
		for _, m := range fanTextRE.FindAllStringSubmatch(seg, -1) {
			var v [4]float64
			for n := range v {
				v[n], _ = strconv.ParseFloat(m[n+1], 64)
			}
			tx, ty, rot, size := v[0], v[1], v[2]*math.Pi/180, v[3]
			w := fanCharWidth * size * float64(utf8.RuneCountInString(html.UnescapeString(m[5])))
			for _, c := range [][2]float64{{-w / 2, -size / 2}, {w / 2, -size / 2}, {-w / 2, size / 2}, {w / 2, size / 2}} {
				x := tx + c[0]*math.Cos(rot) - c[1]*math.Sin(rot) - l.cx
				y := ty + c[0]*math.Sin(rot) + c[1]*math.Cos(rot) - l.cy
				r, a := math.Hypot(x, y), math.Atan2(x, -y)*180/math.Pi
				if a > to+eps {
					a -= 360
				} else if a < from-eps {
					a += 360
				}
				inAngle := (k == 0 && l.arc == 360) || (a >= from-eps && a <= to+eps)
				if r < in-eps || r > out+eps || !inAngle {
					t.Errorf("segment %d: %q leaves it at radius %.1f, angle %.1f; segment is %g to %g, %g to %g", no, m[5], r, a, in, out, from, to)
				}
			}
		}
	}
}

func TestChartFanSVG(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.svg")
	code, stdout, stderr := run(t, "chart", "fan", chartPedigree, "@I1@", "-o", out)
	if code != ExitOK || stdout != "" || stderr != "" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	svg, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	segments := fanSegmentsOf(t, string(svg))
	if len(segments) != 31 {
		t.Fatalf("%d segments, want 1 + 2 + 4 + 8 + 16:\n%s", len(segments), svg)
	}
	l := newFanLayout(180, 5)
	first := regexp.MustCompile(`<path d="M([-\d.]+) ([-\d.]+)`)
	for no := 2; no <= 31; no++ {
		seg := segments[no]
		m := first.FindStringSubmatch(seg)
		if m == nil {
			t.Fatalf("segment %d has no path:\n%s", no, seg)
		}
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		// Each ring's segments start on its outer edge, the father's line
		// left of the center and the mother's right of it.
		k := bits.Len(uint(no)) - 1
		_, outer := l.radii(k)
		if r := math.Hypot(x-l.cx, y-l.cy); math.Abs(r-outer) > 0.05 {
			t.Errorf("segment %d starts at radius %.2f, want %g: ring %d", no, r, outer, k)
		}
		if father := no < 3<<(k-1); father != (x < l.cx-0.01) {
			t.Errorf("segment %d starts at x %g, center %g: father's line %v", no, x, l.cx, father)
		}
		// The file numbers its xrefs as in an Ahnentafel.
		if strings.Contains(seg, "<title>") != strings.Contains(seg, fmt.Sprintf("<title>@I%d@</title>", no)) {
			t.Errorf("segment %d holds another person:\n%s", no, seg)
		}
	}
	if !strings.Contains(segments[1], ">Abe /Example/<") || !strings.Contains(segments[1], ">1989–<") || !strings.Contains(segments[2], ">1960–2015<") {
		t.Errorf("segments 1 and 2 lack names and years:\n%s\n%s", segments[1], segments[2])
	}
	// @I18@ is not in the file: an outlined empty segment.
	if seg := segments[18]; !strings.Contains(seg, `fill="#ffffff" stroke=`) || strings.Contains(seg, "<text") {
		t.Errorf("segment 18 is not empty:\n%s", seg)
	}
	checkFanFits(t, string(svg), l)

	if _, stdout, _ := run(t, "chart", "fan", chartPedigree, "I1"); stdout != string(svg) {
		t.Errorf("stdout differs from -o")
	}
}

// TestChartFanRenders converts charts to PDF with rsvg-convert when it is
// installed: it must report nothing.
func TestChartFanRenders(t *testing.T) {
	rsvg, err := exec.LookPath("rsvg-convert")
	if err != nil {
		t.Skip("rsvg-convert is not installed")
	}
	for _, args := range [][]string{
		{chartPedigree},
		{"--arc", "240", chartPedigreeCollapse},
		{"--arc", "360", "--color", "line", "--generations", "7", chartPedigree},
	} {
		_, svg, _ := run(t, append(append([]string{"chart", "fan"}, args...), "@I1@")...)
		var pdf, errOut bytes.Buffer
		render := exec.Command(rsvg, "-f", "pdf")
		render.Stdin, render.Stdout, render.Stderr = strings.NewReader(svg), &pdf, &errOut
		if err := render.Run(); err != nil || errOut.Len() > 0 || !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF")) {
			t.Errorf("%v: rsvg-convert: %v, stderr = %q", args, err, errOut.String())
		}
	}
}

// TestChartFanFits draws the person and six generations of long names, one ancestor
// missing, at each arc.
func TestChartFanFits(t *testing.T) {
	file := fanFile(t, 7, 5, func(n int) string {
		return fmt.Sprintf("Bartholomew Maximilian Montgomery %d /Featherstonehaugh-Worthington/", n)
	})
	for _, arc := range fanArcs {
		t.Run(strconv.Itoa(arc), func(t *testing.T) {
			_, svg, stderr := run(t, "chart", "fan", "--generations", "6", "--arc", strconv.Itoa(arc), file, "@I1@")
			segments := fanSegmentsOf(t, svg)
			if len(segments) != 127 {
				t.Fatalf("%d segments, want 127; stderr = %q", len(segments), stderr)
			}
			checkFanFits(t, svg, newFanLayout(float64(arc), 7))
			for no, seg := range segments {
				// @I5@ is detached from @I2@: their segments, and those of
				// their ancestors, are empty.
				missing := false
				for n := no; n > 1; n /= 2 {
					missing = missing || n == 5
				}
				if missing {
					if !strings.Contains(seg, `fill="#ffffff" stroke=`) || strings.Contains(seg, "<title>") || strings.Contains(seg, "<text") {
						t.Errorf("segment %d is not empty:\n%s", no, seg)
					}
					continue
				}
				name := regexp.MustCompile(`font-weight="bold">([^<]*)<`).FindStringSubmatch(seg)
				if name == nil || (name[1] != "Featherstonehaugh-Worthington" && !strings.HasPrefix(name[1], "Bartholomew")) {
					t.Errorf("segment %d has no name:\n%s", no, seg)
				}
			}
		})
	}
}

func TestChartFanColor(t *testing.T) {
	_, svg, _ := run(t, "chart", "fan", "--arc", "360", "--color", "line", chartPedigree, "@I1@")
	segments := fanSegmentsOf(t, svg)
	if !strings.Contains(segments[1], "<circle ") {
		t.Errorf("the center of a full circle is not a circle:\n%s", segments[1])
	}
	fillOf := func(no int) string {
		m := regexp.MustCompile(`fill="(#[0-9a-f]+)"`).FindStringSubmatch(segments[no])
		if m == nil {
			t.Fatalf("segment %d has no fill:\n%s", no, segments[no])
		}
		return m[1]
	}
	seen := map[string]int{}
	for g := 4; g <= 7; g++ {
		if n, ok := seen[fillOf(g)]; ok {
			t.Errorf("segments %d and %d share a fill", n, g)
		}
		seen[fillOf(g)] = g
		// Each grandparent's ancestors share their fill.
		for _, no := range []int{2 * g, 2*g + 1} {
			if fillOf(no) != fillOf(g) {
				t.Errorf("segment %d is %s, segment %d %s", no, fillOf(no), g, fillOf(g))
			}
		}
	}
	// By generation, a ring shares one fill and the next ring another.
	_, svg, _ = run(t, "chart", "fan", chartPedigree, "@I1@")
	segments = fanSegmentsOf(t, svg)
	if fillOf(4) != fillOf(7) || fillOf(4) == fillOf(8) {
		t.Errorf("by generation: 4 %s, 7 %s, 8 %s", fillOf(4), fillOf(7), fillOf(8))
	}
}

func TestChartFanCollapse(t *testing.T) {
	_, svg, _ := run(t, "chart", "fan", chartPedigreeCollapse, "@I1@")
	segments := fanSegmentsOf(t, svg)
	// Hal and Ida fill their segments through Dan (8, 9) and Gina (14, 15).
	for no, xref := range map[int]string{8: "@I8@", 14: "@I8@", 9: "@I10@", 15: "@I10@"} {
		if !strings.Contains(segments[no], "<title>"+xref+"</title>") {
			t.Errorf("segment %d is not %s:\n%s", no, xref, segments[no])
		}
	}
	// The adoptive father is not drawn.
	if strings.Contains(svg, "@I9@") || strings.Contains(svg, "Step /Other/") {
		t.Errorf("the adoptive father is drawn:\n%s", svg)
	}
}

func TestChartFanJSON(t *testing.T) {
	code, stdout, stderr := run(t, "chart", "fan", "--format", "json", "--generations", "3", chartPedigreeCollapse, "I1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var segments []fanSegment
	if err := unmarshalKey([]byte(stdout), "segments", &segments); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	// Segments 10 to 13, whose ancestors are not in the file, are left out.
	var numbers []int
	for _, s := range segments {
		numbers = append(numbers, s.No)
		if s.Generation != bits.Len(uint(s.No))-1 || s.XRef == "" {
			t.Errorf("segment %d = %+v", s.No, s)
		}
	}
	if want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 14, 15}; !slices.Equal(numbers, want) {
		t.Fatalf("segments %v, want %v", numbers, want)
	}
	if s := segments[0]; s.XRef != "@I1@" || s.Name != "Ann /Example/" || s.Birth != "12 MAR 1995" || !s.Living {
		t.Errorf("segment 1 = %+v", s)
	}
	if s := segments[9]; s.XRef != "@I8@" || s.Birth != "1900" || s.Death != "1970" {
		t.Errorf("segment 14 = %+v, want Hal", s)
	}
}

func TestChartFanRedactLiving(t *testing.T) {
	_, stdout, _ := run(t, "--redact-living", "--reference-year", referenceYear, "chart", "fan", chartPedigreeCollapse, "@I1@")
	seg := fanSegmentsOf(t, stdout)[1]
	if !strings.Contains(seg, `font-weight="bold">Living</text>`) || strings.Contains(stdout, "Ann") || strings.Contains(seg, "1995") || strings.Count(seg, "<text") != 1 {
		t.Errorf("segment 1 is not redacted:\n%s", seg)
	}
	if !strings.Contains(stdout, ">Bob /Example/<") {
		t.Errorf("Bob, not living, is redacted:\n%s", stdout)
	}
}

func TestChartFanHelp(t *testing.T) {
	_, stdout, _ := run(t, "chart", "fan", "--help")
	for _, want := range []string{"--generations", "--arc", "--color", "rsvg-convert -f pdf"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, stdout)
		}
	}
}

func TestChartFanErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"generations too few", []string{"chart", "fan", "--generations", "0", chartPedigree, "I1"}, ExitUsage},
		{"generations too many", []string{"chart", "fan", "--generations", "8", chartPedigree, "I1"}, ExitUsage},
		{"arc", []string{"chart", "fan", "--arc", "270", chartPedigree, "I1"}, ExitUsage},
		{"color", []string{"chart", "fan", "--color", "sex", chartPedigree, "I1"}, ExitUsage},
		{"one argument", []string{"chart", "fan", chartPedigree}, ExitUsage},
		{"no such record", []string{"chart", "fan", chartPedigree, "I99"}, ExitError},
		{"a family", []string{"chart", "fan", chartPedigree, "F1"}, ExitError},
		{"output is input", []string{"chart", "fan", chartPedigree, "I1", "-o", chartPedigree}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := run(t, tt.args...); code != tt.code || stderr == "" {
				t.Errorf("exit = %d, stderr = %q, want exit %d and a message", code, stderr, tt.code)
			}
		})
	}
}
