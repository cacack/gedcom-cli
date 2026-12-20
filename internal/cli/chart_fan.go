package cli

import (
	"fmt"
	"io"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// minFanGenerations and maxFanGenerations bound --generations, the
// generations beyond the person: the last ring of a fan holds 2^N segments,
// which past 128 are too narrow to read.
const minFanGenerations, maxFanGenerations = 1, 7

// fanArcs are the spans --arc accepts, in degrees.
var fanArcs = []int{180, 240, 360}

// fanColors are --color's values: a fill for each generation's ring, or one
// for each grandparent's quarter of the fan.
var fanColors = []string{"generation", "line"}

// fanGenerationFills fill the rings by generation, the person's first.
var fanGenerationFills = []string{"#eeeeee", "#cfe2f3", "#d9ead3", "#fff2cc", "#fce5cd", "#ead1dc", "#d9d2e9", "#d0e0e3"}

// fanLineFills fill the quarters of the fan by grandparent, Ahnentafel 4 to 7:
// the father's father, the father's mother, the mother's father and the
// mother's mother.
var fanLineFills = []string{"#cfe2f3", "#d9ead3", "#fce5cd", "#ead1dc"}

// fanReport is chart fan's JSON.
type fanReport struct {
	Segments []*fanSegment `json:"segments"`
}

// fanSegment is one segment of a fan chart, numbered as in an Ahnentafel: the
// person is 1, the father of n is 2n and the mother 2n+1. An empty segment,
// one whose ancestor is not in the file, has no xref and no person, and is
// drawn but not in JSON.
type fanSegment struct {
	No         int       `json:"number"`
	Generation int       `json:"generation"`
	XRef       string    `json:"xref"`
	Name       optString `json:"name"`
	Birth      optString `json:"birth"`
	Death      optString `json:"death"`
	Living     bool      `json:"living"`
	person     *gedcom.Individual
}

func newChartFanCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fan <file> <xref>",
		Short: "Draw a fan chart of a person's ancestors as SVG",
		Long: fmt.Sprintf(`Draw a fan chart of a person's ancestors as SVG, on stdout or to -o: the
person at the center, their parents in the ring around them, grandparents in
the next, one ring per generation. --generations N draws %s
(default 4; %d to %d). The xref may be given without its @ delimiters. The CLI lays the chart out
itself; no Graphviz is needed. To make a PDF, convert the SVG with
rsvg-convert, or open it in a browser and print it:

  gedcom chart fan family.ged @I1@ -o fan.svg && rsvg-convert -f pdf -o fan.pdf fan.svg

--arc is the fan's span in degrees: 180 (the default, a half circle), 240 or
360 (a full circle). Each segment is the place of an Ahnentafel number: the
person is 1, the father of n is 2n and the mother 2n+1, and a ring's
segments run clockwise from the father's father's line, so the father's
ancestors are on the left half and the mother's on the right.

A segment holds the name as written and the years of birth and death. In
the first three rings around the person the name and years are written
across the ring; beyond them, where segments are narrow, the name alone is
written along the radius. Text shrinks to fit its segment; a name too long
for it is cut to the surname. An ancestor not in the file leaves their
segment empty but outlined, and the segments of their ancestors with it, so
the gaps in the research show.

--color generation (the default) fills each ring in a color of its own;
--color line fills the four quarters of the fan, each grandparent's line, in
four colors, and the person and parents in gray.

An ancestor reached more than once (pedigree collapse, such as a cousin
marriage) fills every segment they hold, as do their ancestors.

Only birth links are followed: a parent family counts when the child's FAMC
to it has %s. A parent reached only through
%s, such as a step-parent, is
not drawn. When a person has more than one birth family, the first in FAMC
order is drawn.

--format json writes the segments instead of SVG, under "segments", in
number order: each has number, generation (0 for the person), xref, name,
birth and death (dates as written, null when absent) and living. An empty
segment is left out, as chart pedigree leaves out an unknown ancestor, so a
gap in the numbers is a gap in the research.

With --redact-living a presumed-living person's segment reads Living, with
no dates.

%s`, generationsBeyond, minFanGenerations, maxFanGenerations, birthPedigree, nonBirthLink, linkRule),
		Example: `  gedcom chart fan family.ged @I1@ -o fan.svg
  gedcom chart fan family.ged I1 | rsvg-convert -f pdf -o fan.pdf
  gedcom chart fan --generations 6 --arc 360 --color line family.ged I1 -o fan.svg
  gedcom --redact-living chart fan family.ged I1 -o fan.svg
  gedcom chart fan --format json family.ged I1 | jq '[.segments[] | select(.living | not) | .number]'`,
		Args: exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			generations, err := cmd.Flags().GetInt("generations")
			if err != nil {
				return err
			}
			if generations < minFanGenerations || generations > maxFanGenerations {
				return usageError{fmt.Errorf("invalid --generations %d: want %d to %d", generations, minFanGenerations, maxFanGenerations)}
			}
			arc, err := cmd.Flags().GetInt("arc")
			if err != nil {
				return err
			}
			if !slices.Contains(fanArcs, arc) {
				return usageError{fmt.Errorf("invalid --arc %d: want 180, 240 or 360", arc)}
			}
			color, err := cmd.Flags().GetString("color")
			if err != nil {
				return err
			}
			if !slices.Contains(fanColors, color) {
				return usageError{fmt.Errorf("invalid --color %q: want %s", color, strings.Join(fanColors, " or "))}
			}
			doc, living, err := openDocument(cmd, args[0])
			if err != nil {
				return err
			}
			found, err := findRecords(doc, args[1:])
			if err != nil {
				return err
			}
			person, ok := found[0].GetIndividual()
			if !ok {
				return fmt.Errorf("%s is not an individual", found[0].XRef)
			}
			rings := generations + 1 // the person's disk, then a ring per generation
			segments := fanSegments(doc, person, rings, living)
			if format == formatJSON {
				known := slices.DeleteFunc(slices.Clone(segments), func(s *fanSegment) bool { return s.person == nil })
				return writeChart(cmd, args[0], func(w io.Writer) error { return writeJSON(w, fanReport{Segments: known}) })
			}
			layout := newFanLayout(float64(arc), rings)
			return writeChart(cmd, args[0], func(w io.Writer) error { return layout.writeSVG(w, segments, color) })
		},
	}
	cmd.Flags().Int("generations", 4, fmt.Sprintf("draw %s (%d to %d)", generationsBeyond, minFanGenerations, maxFanGenerations))
	cmd.Flags().Int("arc", 180, "the fan's span in degrees: 180, 240 or 360")
	cmd.Flags().String("color", "generation", "fill the segments by generation or by grandparent line: generation or line")
	addChartOutputFlag(cmd)
	return cmd
}

// fanSegments are the 2^rings - 1 segments of person's fan, in number
// order: each ancestor at every number they hold, by the birth links
// birthParents follows.
func fanSegments(doc *gedcom.Document, person *gedcom.Individual, rings int, living map[*gedcom.Individual]bool) []*fanSegment {
	segments := make([]*fanSegment, 1<<rings-1)
	for k := range segments {
		no := k + 1
		s := &fanSegment{No: no, Generation: bits.Len(uint(no)) - 1}
		segments[k] = s
		switch {
		case no == 1:
			s.person = person
		case segments[no/2-1].person != nil:
			father, mother, _ := birthParents(doc, segments[no/2-1].person)
			s.person = father
			if no%2 == 1 {
				s.person = mother
			}
		}
		if i := s.person; i != nil {
			s.XRef, s.Name, s.Living = i.XRef, optString(i.FullName()), living[i]
			s.Birth, s.Death = eventDate(i.BirthEvent()), eventDate(i.DeathEvent())
		}
	}
	return segments
}

// The fan's layout, in SVG user units (pixels).
const (
	fanMargin     = 20.0
	fanTitle      = 28.0  // the title's band above the fan
	fanCenter     = 64.0  // the radius of the person's disk
	fanArcRing    = 52.0  // the width of a ring whose text runs across it
	fanArcRings   = 3     // the rings, after the person, whose text runs across them
	fanRadialRing = 120.0 // the width of a ring whose text runs along the radius
	fanPad        = 3.0   // between text and a segment's edge
	fanNameFont   = 11.0
	fanYearsFont  = 9.0
	fanMinFont    = 7.0  // the smallest font before a name is cut to the surname
	fanCharWidth  = 0.62 // a generous average character width, in ems
)

// fanLayout places a fan of rings rings, the person's disk included, over arc degrees. Angles are
// clockwise from straight up, the fan spanning -arc/2 to arc/2.
type fanLayout struct {
	arc           float64
	rings         int
	cx, cy        float64 // the center of the fan
	width, height float64
}

func newFanLayout(arc float64, rings int) fanLayout {
	l := fanLayout{arc: arc, rings: rings}
	_, r := l.radii(rings - 1)
	// The fan's bounds: the center, the ends of its arc and each compass
	// point the arc passes.
	minX, maxX, minY, maxY := 0.0, 0.0, 0.0, 0.0
	for _, a := range []float64{-arc / 2, arc / 2, -180, -90, 0, 90, 180} {
		if math.Abs(a) > arc/2 {
			continue
		}
		x, y := polar(r, a)
		minX, maxX, minY, maxY = min(minX, x), max(maxX, x), min(minY, y), max(maxY, y)
	}
	l.cx, l.cy = fanMargin-minX, fanMargin+fanTitle-minY
	l.width, l.height = maxX-minX+2*fanMargin, maxY-minY+2*fanMargin+fanTitle
	return l
}

// polar is the offset from the fan's center of the point at radius r and
// angle a, in degrees clockwise from straight up.
func polar(r, a float64) (x, y float64) {
	rad := a * math.Pi / 180
	return r * math.Sin(rad), -r * math.Cos(rad)
}

// radii are the inner and outer radius of generation k's ring; the person's,
// generation 0, is the disk at the center.
func (l fanLayout) radii(k int) (in, out float64) {
	if k == 0 {
		return 0, fanCenter
	}
	in = fanCenter + fanArcRing*float64(min(k-1, fanArcRings)) + fanRadialRing*float64(max(k-1-fanArcRings, 0))
	if k <= fanArcRings {
		return in, in + fanArcRing
	}
	return in, in + fanRadialRing
}

// angles are the angles segment no spans: its generation's ring divided
// evenly, in number order clockwise.
func (l fanLayout) angles(no int) (from, to float64) {
	k := bits.Len(uint(no)) - 1
	step := l.arc / float64(int(1)<<k)
	from = -l.arc/2 + float64(no-(1<<k))*step
	return from, from + step
}

// point is the chart's point at radius r and angle a.
func (l fanLayout) point(r, a float64) string {
	x, y := polar(r, a)
	return num(l.cx+x) + " " + num(l.cy+y)
}

// path is the outline of segment no.
func (l fanLayout) path(no int) string {
	from, to := l.angles(no)
	in, out := l.radii(bits.Len(uint(no)) - 1)
	large := "0"
	if to-from > 180 {
		large = "1"
	}
	if in == 0 {
		return fmt.Sprintf("M%s %sL%sA%s %s 0 %s 1 %sZ", num(l.cx), num(l.cy), l.point(out, from), num(out), num(out), large, l.point(out, to))
	}
	return fmt.Sprintf("M%sA%s %s 0 %s 1 %sL%sA%s %s 0 %s 0 %sZ",
		l.point(out, from), num(out), num(out), large, l.point(out, to),
		l.point(in, to), num(in), num(in), large, l.point(in, from))
}

// fanText is a line of a segment's text: centered on (x, y) and turned by
// rotate degrees clockwise.
type fanText struct {
	x, y, rotate, size float64
	text               string
	bold               bool
}

// text is the lines segment s is labeled with, each fitted to the segment.
func (l fanLayout) text(s *fanSegment) []fanText {
	name := string(s.Name)
	if name == "" {
		name = s.XRef
	}
	surname := name
	if n := s.person.Name(); n != nil && n.Surname != "" {
		surname = n.Surname
	}
	from, to := l.angles(s.No)
	mid, half := (from+to)/2, (to-from)/2
	in, out := l.radii(s.Generation)
	k := s.Generation

	if k > fanArcRings {
		// Along the radius, centered in the ring, upright: reading outward
		// on the right half and inward on the left.
		rotate := mid - 90
		if mid < 0 {
			rotate = mid + 90
		}
		thick := 2 * ((in+fanPad)*math.Tan(min(half, 89)*math.Pi/180) - fanPad)
		fit := func(s string) float64 {
			long := (out - in - 2*fanPad) / (fanCharWidth*float64(utf8.RuneCountInString(s)) + 1)
			return min(fanNameFont, thick, long)
		}
		size := fit(name)
		if size < fanMinFont && fit(surname) > size {
			name, size = surname, fit(surname)
		}
		x, y := polar((in+out)/2, mid)
		return []fanText{{x: l.cx + x, y: l.cy + y, rotate: rotate, size: size, text: name, bold: true}}
	}

	// Across the ring, or the disk at the center: upright, so turned by the
	// angle in the top half and half a turn more in the bottom one, with
	// the name above the years.
	years := fanYears(s.person)
	type line struct {
		text string
		size float64
		at   float64 // the line's center, as a share of the ring's width
	}
	// The positions are tuned by eye; checkFanFits in the tests holds every
	// arc to them. In a ring the name sits in the outer part, where the
	// segment is wider, and the years in the inner part below it.
	name1, years1 := line{name, fanNameFont, 0.66}, line{years, fanYearsFont, 0.3}
	rotate, flip := mid, false
	switch {
	case k == 0 && l.arc == 360:
		// The whole disk: the name just above the center and the years
		// just below it (a negative share is past the center), unturned.
		rotate, name1.at, years1.at = 0, 0.12, -0.15
	case k == 0:
		// The half or wedge of a disk above the center: both lines above
		// it, the name in the wider upper part and the years nearer the
		// center, clear of the disk's straight edges.
		rotate, name1.at, years1.at = 0, 0.55, 0.22
	case mid > 90:
		rotate, flip = mid-180, true
	case mid < -90:
		rotate, flip = mid+180, true
	}
	if flip {
		name1.at, years1.at = 1-name1.at, 1-years1.at
	}
	var lines []fanText
	for n, ln := range []line{name1, years1} {
		if ln.text == "" {
			continue
		}
		r, a := in+ln.at*(out-in), mid
		if r < 0 {
			r, a = -r, a+180
		}
		// The room either side of the line's center: within the outer
		// circle, and for a ring within the segment's sides too.
		room := func(size float64) float64 {
			d := math.Abs(in + ln.at*(out-in))
			h := math.Sqrt(max(0, (out-fanPad)*(out-fanPad)-(d+size/2)*(d+size/2)))
			if k > 0 && half < 89 {
				h = min(h, (d-size/2)*math.Tan(half*math.Pi/180)-fanPad)
			}
			return h
		}
		size, text := fitAcross(ln.text, ln.size, room)
		if n == 0 && size < fanMinFont {
			if s2, t2 := fitAcross(surname, ln.size, room); s2 > size {
				size, text = s2, t2
			}
		}
		if size <= 0 {
			continue
		}
		x, y := polar(r, a)
		lines = append(lines, fanText{x: l.cx + x, y: l.cy + y, rotate: rotate, size: size, text: text, bold: n == 0})
	}
	return lines
}

// fitAcross is the largest font size, at most size, at which text's half
// width is within room at that size; 0 when there is none.
func fitAcross(text string, size float64, room func(float64) float64) (float64, string) {
	per := fanCharWidth * float64(utf8.RuneCountInString(text)) / 2
	for ; size > 0.5; size -= 0.25 {
		if per*size <= room(size) {
			return size, text
		}
	}
	return 0, text
}

// fanYears is i's years of birth and death, such as "1900–1970", "1900–" or
// "–1970"; "" when the file holds neither as a year.
func fanYears(i *gedcom.Individual) string {
	birth, hasBirth := eventYear(i.BirthDate())
	death, hasDeath := eventYear(i.DeathDate())
	var s string
	if hasBirth {
		s = strconv.Itoa(birth)
	}
	if hasDeath {
		return s + "–" + strconv.Itoa(death)
	}
	if hasBirth {
		return s + "–"
	}
	return ""
}

// fill is segment s's fill by color: by generation, or by grandparent line
// with the person and parents in gray.
func (l fanLayout) fill(s *fanSegment, color string) string {
	if s.person == nil {
		return "#ffffff"
	}
	if color == "line" {
		if s.Generation < 2 {
			return fanGenerationFills[0]
		}
		return fanLineFills[s.No>>(s.Generation-2)-4]
	}
	return fanGenerationFills[s.Generation%len(fanGenerationFills)]
}

// writeSVG draws the segments as an SVG document, filled by color.
func (l fanLayout) writeSVG(w io.Writer, segments []*fanSegment, color string) error {
	var s strings.Builder
	fmt.Fprintf(&s, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="%[1]s" height="%[2]s" viewBox="0 0 %[1]s %[2]s" font-family="Helvetica, Arial, sans-serif">
`, num(l.width), num(l.height))
	title := "Fan chart"
	if name := segments[0].Name; name != "" {
		title += " · " + string(name)
	}
	fmt.Fprintf(&s, "<title>%s</title>\n", svgText(title))
	s.WriteString("<rect width=\"100%\" height=\"100%\" fill=\"#ffffff\"/>\n")
	fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" font-size=\"14\" font-weight=\"bold\">%s</text>\n", fanMargin, fanMargin+14, svgText(title))
	for _, seg := range segments {
		fmt.Fprintf(&s, "<g id=\"seg-%d\">\n", seg.No)
		stroke := "#555555"
		if seg.person == nil {
			stroke = "#aaaaaa"
		} else {
			fmt.Fprintf(&s, "<title>%s</title>\n", svgText(seg.XRef))
		}
		if seg.No == 1 && l.arc == 360 {
			fmt.Fprintf(&s, "<circle cx=\"%s\" cy=\"%s\" r=\"%s\" fill=%q stroke=%q/>\n", num(l.cx), num(l.cy), num(fanCenter), l.fill(seg, color), stroke)
		} else {
			fmt.Fprintf(&s, "<path d=\"%s\" fill=%q stroke=%q/>\n", l.path(seg.No), l.fill(seg, color), stroke)
		}
		if seg.person != nil {
			for _, t := range l.text(seg) {
				weight := ""
				if t.bold {
					weight = ` font-weight="bold"`
				}
				// The baseline is a third of the size below the line's
				// center, which centers the letters on it.
				fmt.Fprintf(&s, "<text transform=\"translate(%s %s) rotate(%s)\" y=\"%s\" font-size=\"%s\" text-anchor=\"middle\"%s>%s</text>\n",
					num(t.x), num(t.y), num(t.rotate), num(0.35*t.size), num(t.size), weight, svgText(t.text))
			}
		}
		s.WriteString("</g>\n")
	}
	s.WriteString("</svg>\n")
	_, err := io.WriteString(w, s.String())
	return err
}

// num is v rounded to two decimals, for SVG.
func num(v float64) string {
	v = math.Round(v*100) / 100
	if v == 0 {
		v = 0 // no "-0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
