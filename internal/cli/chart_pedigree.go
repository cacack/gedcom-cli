package cli

import (
	"errors"
	"fmt"
	"html"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// minPedigreeGenerations and maxPedigreeGenerations bound --generations,
// the generations beyond the person: a chart's first box cannot also be its
// last column, and the last of its N+1 columns holds 2^N boxes.
const minPedigreeGenerations, maxPedigreeGenerations = 1, 9

// pedigreeChart is one numbered chart of chart pedigree: its boxes in
// Ahnentafel order, and the box of an earlier chart it continues.
type pedigreeChart struct {
	Chart     int            `json:"chart"`
	Continues *pedigreeRef   `json:"continues"`
	Boxes     []*pedigreeBox `json:"boxes"`
}

// pedigreeReport is chart pedigree's JSON.
type pedigreeReport struct {
	Charts []*pedigreeChart `json:"charts"`
}

// pedigreeRef names a box: its chart and its number on that chart.
type pedigreeRef struct {
	Chart int `json:"chart"`
	No    int `json:"number"`
}

// pedigreeBox is one box of a chart, numbered as in an Ahnentafel: the person
// is 1, the father of n is 2n and the mother 2n+1. A repeated ancestor's box
// has only its xref, name and See.
type pedigreeBox struct {
	No            int          `json:"number"`
	XRef          string       `json:"xref"`
	Name          optString    `json:"name"`
	Birth         optString    `json:"birth"`
	BirthPlace    optString    `json:"birth_place"`
	Death         optString    `json:"death"`
	DeathPlace    optString    `json:"death_place"`
	Marriage      optString    `json:"marriage"`
	MarriagePlace optString    `json:"marriage_place"`
	Living        bool         `json:"living"`
	ContinuedOn   *int         `json:"continued_on"`
	See           *pedigreeRef `json:"see"`
	sex           string
	from          *pedigreeRef // the box a continuation chart's first box is
}

func newChartPedigreeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pedigree <file> <xref>",
		Short: "Draw a box pedigree chart of a person's ancestors as SVG",
		Long: fmt.Sprintf(`Draw a box pedigree chart of a person's ancestors as SVG, on stdout or to -o:
the person at the left, their parents to the right, grandparents beyond, one
column per generation. --generations N draws %s (default 3;
%d to %d). The xref may be given without its @ delimiters. The CLI lays the chart out itself; no
Graphviz is needed. To make a PDF, convert the SVG with rsvg-convert, or open
it in a browser and print it:

  gedcom chart pedigree family.ged @I1@ -o chart.svg && rsvg-convert -f pdf -o chart.pdf chart.svg

Each box is numbered as in an Ahnentafel: the person is 1, the father of n is
2n and the mother 2n+1, so fathers are above mothers. A box holds the name as
written, then the birth, death and marriage dates and places the file holds,
as written; a line the file holds nothing for is left out. The marriage of a
couple is on the father's box, or the mother's when the father's is not
drawn in full. The fill is by SEX: blue for M, pink for F, gray otherwise.

An ancestor in the last column with birth parents in the file is marked
"continued on chart N". --continuations writes those charts too: chart 1 for
the person given, then one chart for each such ancestor, which starts from
them and reads "from chart N, no. M". Charts are numbered in the order they
are reached: chart 1's continuations top to bottom, then theirs. With
--continuations, -o is required and names an existing directory, which gets
pedigree-1.svg, pedigree-2.svg and so on, or else a file prefix: -o smith
writes smith-1.svg, smith-2.svg. An -o ending in / always names a directory.
Each file written is listed on stdout.

An ancestor reached more than once (pedigree collapse, such as a cousin
marriage) is drawn in full the first time, in chart then box order, and
each later time as a dashed box with the name and "see chart N, no. M",
without its ancestors.

Only birth links are followed: a parent family counts when the child's FAMC
to it has %s. A parent reached only through
%s, such as a step-parent, is
not drawn. When a person has more than one birth family, the first in FAMC
order is drawn.

--format json writes the charts' data instead of SVG: "charts", a list of
charts, each with chart, continues (null, or the chart and number of the box
it continues) and boxes; each box has number, xref, name, birth, birth_place,
death, death_place, marriage, marriage_place (as written, null when absent),
living, continued_on (null or a chart) and see (null, or the chart and number
of the full box). An unknown ancestor has no box. Without --continuations only
chart 1 is written, to stdout or -o.

With --redact-living a presumed-living person's box reads Living, with no
dates or places.

%s`, generationsBeyond, minPedigreeGenerations, maxPedigreeGenerations, birthPedigree, nonBirthLink, linkRule),
		Example: `  gedcom chart pedigree family.ged @I1@ -o chart.svg
  gedcom chart pedigree family.ged I1 | rsvg-convert -f pdf -o chart.pdf
  gedcom chart pedigree --generations 4 --continuations family.ged I1 -o charts/
  gedcom --redact-living chart pedigree family.ged I1 -o chart.svg
  gedcom chart pedigree --format json --continuations family.ged I1 | jq '.charts[].continues'`,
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
			if generations < minPedigreeGenerations || generations > maxPedigreeGenerations {
				return usageError{fmt.Errorf("invalid --generations %d: want %d to %d", generations, minPedigreeGenerations, maxPedigreeGenerations)}
			}
			continuations, err := cmd.Flags().GetBool("continuations")
			if err != nil {
				return err
			}
			out, err := cmd.Flags().GetString("output")
			if err != nil {
				return err
			}
			files := continuations && format != formatJSON
			if files && (out == "" || out == stdio) {
				return usageError{errors.New("--continuations writes one file per chart: -o must name a directory or a file prefix")}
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
			columns := generations + 1 // the person's own column, then theirs
			charts := pedigreeCharts(doc, person, columns, living)
			if !continuations {
				charts = charts[:1]
			}
			switch {
			case format == formatJSON:
				return writeChart(cmd, args[0], func(w io.Writer) error { return writeJSON(w, pedigreeReport{Charts: charts}) })
			case !files:
				return writeChart(cmd, args[0], func(w io.Writer) error { return writePedigreeSVG(w, charts[0], columns) })
			}
			paths, err := pedigreePaths(out, len(charts))
			if err != nil {
				return err
			}
			for _, path := range paths {
				if err := notInput(path, args[0]); err != nil {
					return err
				}
			}
			for n, path := range paths {
				chart := charts[n]
				if err := writeFileAtomic(path, func(w io.Writer) error { return writePedigreeSVG(w, chart, columns) }); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), path)
			}
			return nil
		},
	}
	cmd.Flags().Int("generations", 3, fmt.Sprintf("draw %s on each chart (%d to %d)", generationsBeyond, minPedigreeGenerations, maxPedigreeGenerations))
	cmd.Flags().Bool("continuations", false, "write the continuation charts too; -o names a directory or a file prefix")
	addChartOutputFlag(cmd)
	return cmd
}

// pedigreeCharts is person's ancestry as numbered charts of columns
// columns each, the person's included, by the rules chart pedigree's help states. The first is
// person's own; the rest are its continuations, in the order reached.
func pedigreeCharts(doc *gedcom.Document, person *gedcom.Individual, columns int, living map[*gedcom.Individual]bool) []*pedigreeChart {
	type pending struct {
		chart *pedigreeChart
		root  *pedigreeBox
		who   *gedcom.Individual
	}
	first := pedigreeBoxOf(1, person, living)
	seen := map[*gedcom.Individual]pedigreeRef{person: {Chart: 1, No: 1}}
	queue := []pending{{&pedigreeChart{Chart: 1}, first, person}}
	var charts []*pedigreeChart
	last := 1 << (columns - 1) // the first number in the last column
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		c := p.chart
		charts = append(charts, c)
		people := map[int]*gedcom.Individual{1: p.who}
		c.Boxes = []*pedigreeBox{p.root}
		for n := 0; n < len(c.Boxes); n++ {
			box := c.Boxes[n]
			if box.See != nil || box.No >= last {
				continue
			}
			father, mother, fam := birthParents(doc, people[box.No])
			married := false // the marriage is on a box
			for no, parent := range []*gedcom.Individual{father, mother} {
				no += 2 * box.No
				if parent == nil {
					continue
				}
				people[no] = parent
				if ref, ok := seen[parent]; ok {
					c.Boxes = append(c.Boxes, &pedigreeBox{No: no, XRef: parent.XRef, Name: optString(parent.FullName()), Living: living[parent], See: &ref, sex: parent.Sex})
					continue
				}
				seen[parent] = pedigreeRef{Chart: c.Chart, No: no}
				parentBox := pedigreeBoxOf(no, parent, living)
				if !married {
					marriage := fam.MarriageEvent()
					parentBox.Marriage, parentBox.MarriagePlace = eventDate(marriage), optString(marriage.PlaceName())
					married = true
				}
				c.Boxes = append(c.Boxes, parentBox)
			}
		}
		// The boxes were added a column at a time, so they are in number
		// order; the last column's are reached last.
		for _, box := range c.Boxes {
			if box.No < last || box.See != nil {
				continue
			}
			if father, mother, _ := birthParents(doc, people[box.No]); father == nil && mother == nil {
				continue
			}
			next := len(charts) + len(queue) + 1
			box.ContinuedOn = &next
			root := *box
			from := &pedigreeRef{Chart: c.Chart, No: box.No}
			root.No, root.ContinuedOn, root.from = 1, nil, from
			queue = append(queue, pending{&pedigreeChart{Chart: next, Continues: from}, &root, people[box.No]})
		}
	}
	return charts
}

// pedigreeBoxOf is i's box at number no, without a marriage.
func pedigreeBoxOf(no int, i *gedcom.Individual, living map[*gedcom.Individual]bool) *pedigreeBox {
	return &pedigreeBox{
		No:         no,
		XRef:       i.XRef,
		Name:       optString(i.FullName()),
		Birth:      eventDate(i.BirthEvent()),
		BirthPlace: optString(i.BirthPlace()),
		Death:      eventDate(i.DeathEvent()),
		DeathPlace: optString(i.DeathPlace()),
		Living:     living[i],
		sex:        i.Sex,
	}
}

// birthParents are the husband and wife of i's first birth family, the first
// family in FAMC order that a link gedcom-go's IsBirthPedigree passes leads
// to, and that family; all nil when there is none.
func birthParents(doc *gedcom.Document, i *gedcom.Individual) (father, mother *gedcom.Individual, fam *gedcom.Family) {
	for _, link := range i.ParentLinks(doc) {
		if gedcom.IsBirthPedigree(link.Pedigree) {
			return link.Family.HusbandIndividual(doc), link.Family.WifeIndividual(doc), link.Family
		}
	}
	return nil, nil, nil
}

// pedigreePaths are the files --continuations writes n charts to: pedigree-N.svg in
// out when it is a directory, else out, less any .svg, then -N.svg. An out
// ending in a path separator names a directory, which must exist.
func pedigreePaths(out string, n int) ([]string, error) {
	prefix := strings.TrimSuffix(out, ".svg") + "-"
	info, err := os.Stat(out)
	switch {
	case err == nil && info.IsDir():
		prefix = filepath.Join(out, "pedigree-")
	case strings.HasSuffix(out, "/") || strings.HasSuffix(out, string(filepath.Separator)):
		return nil, usageError{fmt.Errorf("-o %s names a directory that does not exist; make it first", out)}
	}
	paths := make([]string, n)
	for k := range paths {
		paths[k] = filepath.Clean(prefix + strconv.Itoa(k+1) + ".svg")
	}
	return paths, nil
}

// The chart's layout, in SVG user units (pixels).
const (
	pedMargin    = 20.0
	pedTitle     = 28.0 // the title's band above the boxes
	pedPad       = 6.0  // inside a box
	pedLine      = 13.0 // a line of text
	pedLines     = 5    // name, birth, death, marriage and a note
	pedBoxHeight = 2*pedPad + pedLines*pedLine
	pedSlot      = pedBoxHeight + 8 // a box of the last column and its gap
	pedColGap    = 28.0
	pedMinWidth  = 150.0
	pedCharWidth = 6.2 // a generous average for 10px Helvetica
)

// pedigreeLines are a box's lines of text: name, then birth, death and
// marriage as the file holds them, then a note naming another box or chart.
func (b *pedigreeBox) lines() (name string, facts []string, note string) {
	name = string(b.Name)
	if name == "" {
		name = b.XRef
	}
	if b.See != nil {
		return name, nil, fmt.Sprintf("see chart %d, no. %d", b.See.Chart, b.See.No)
	}
	for _, f := range [][3]optString{{"b.", b.Birth, b.BirthPlace}, {"d.", b.Death, b.DeathPlace}, {"m.", b.Marriage, b.MarriagePlace}} {
		var parts []string
		for _, s := range f[1:] {
			if s != "" {
				parts = append(parts, string(s))
			}
		}
		if len(parts) > 0 {
			facts = append(facts, string(f[0])+" "+strings.Join(parts, ", "))
		}
	}
	switch {
	case b.ContinuedOn != nil:
		note = fmt.Sprintf("continued on chart %d", *b.ContinuedOn)
	case b.from != nil:
		note = fmt.Sprintf("from chart %d, no. %d", b.from.Chart, b.from.No)
	}
	return name, facts, note
}

// writePedigreeSVG draws c, a chart of columns columns, as an SVG
// document. Box n is in column k when 2^k <= n < 2^(k+1), each column's boxes
// spread evenly over the height of the last's.
func writePedigreeSVG(w io.Writer, c *pedigreeChart, columns int) error {
	widths := make([]float64, columns)
	for k := range widths {
		widths[k] = pedMinWidth
	}
	column := func(no int) int { return bits.Len(uint(no)) - 1 }
	for _, b := range c.Boxes {
		name, facts, note := b.lines()
		// The name, in bold, shares its line with the box's number.
		width := textWidth(name)*1.1 + float64(len(strconv.Itoa(b.No))+2)*pedCharWidth
		for _, s := range append(facts, note) {
			width = max(width, textWidth(s))
		}
		k := column(b.No)
		widths[k] = max(widths[k], width+2*pedPad)
	}
	xs := make([]float64, columns)
	x := pedMargin
	for k, width := range widths {
		xs[k] = x
		x += width + pedColGap
	}
	height := float64(int(1)<<(columns-1)) * pedSlot
	totalW, totalH := x-pedColGap+pedMargin, pedMargin+pedTitle+height+pedMargin
	top := func(no int) float64 {
		k := column(no)
		per := height / float64(int(1)<<k)
		return pedMargin + pedTitle + (float64(no-(1<<k))+0.5)*per - pedBoxHeight/2
	}

	var s strings.Builder
	fmt.Fprintf(&s, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="%[1]g" height="%[2]g" viewBox="0 0 %[1]g %[2]g" font-family="Helvetica, Arial, sans-serif" font-size="10">
`, totalW, totalH)
	title := "Pedigree chart " + strconv.Itoa(c.Chart)
	if c.Continues != nil {
		title += fmt.Sprintf(" · from chart %d, no. %d", c.Continues.Chart, c.Continues.No)
	}
	fmt.Fprintf(&s, "<title>%s</title>\n", svgText(title))
	fmt.Fprintf(&s, "<rect width=\"100%%\" height=\"100%%\" fill=\"#ffffff\"/>\n")
	fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" font-size=\"14\" font-weight=\"bold\">%s</text>\n", pedMargin, pedMargin+14, svgText(title))

	drawn := map[int]bool{}
	for _, b := range c.Boxes {
		drawn[b.No] = true
	}
	for _, b := range c.Boxes {
		k := column(b.No)
		if k+1 >= columns {
			continue
		}
		fromX, fromY := xs[k]+widths[k], top(b.No)+pedBoxHeight/2
		mid := fromX + pedColGap/2
		for _, parent := range []int{2 * b.No, 2*b.No + 1} {
			if drawn[parent] {
				fmt.Fprintf(&s, "<path d=\"M%g %gH%gV%gH%g\" fill=\"none\" stroke=\"#555555\"/>\n", fromX, fromY, mid, top(parent)+pedBoxHeight/2, xs[k+1])
			}
		}
	}
	for _, b := range c.Boxes {
		k := column(b.No)
		bx, by := xs[k], top(b.No)
		style := fmt.Sprintf("fill=%q stroke=\"#555555\"", fill(b.sex))
		if b.See != nil {
			style = "fill=\"#ffffff\" stroke=\"#555555\" stroke-dasharray=\"4 3\""
		}
		fmt.Fprintf(&s, "<g id=\"box-%d\">\n<title>%s</title>\n", b.No, svgText(b.XRef))
		fmt.Fprintf(&s, "<rect x=\"%g\" y=\"%g\" width=\"%g\" height=\"%g\" rx=\"4\" %s/>\n", bx, by, widths[k], pedBoxHeight, style)
		name, facts, note := b.lines()
		y := by + pedPad + 10
		fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" font-weight=\"bold\">%s</text>\n", bx+pedPad, y, svgText(name))
		fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" text-anchor=\"end\" fill=\"#666666\">%d</text>\n", bx+widths[k]-pedPad, y, b.No)
		for _, fact := range facts {
			y += pedLine
			fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\">%s</text>\n", bx+pedPad, y, svgText(fact))
		}
		if note != "" {
			fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" font-style=\"italic\">%s</text>\n", bx+pedPad, by+pedBoxHeight-pedPad-3, svgText(note))
		}
		s.WriteString("</g>\n")
	}
	s.WriteString("</svg>\n")
	_, err := io.WriteString(w, s.String())
	return err
}

// textWidth is an estimate of s's width at the chart's font size.
func textWidth(s string) float64 {
	return float64(utf8.RuneCountInString(s)) * pedCharWidth
}

// svgText is s as SVG character data: a control character becomes a space,
// as XML allows none, and markup is escaped.
func svgText(s string) string {
	return html.EscapeString(oneLine(s))
}
