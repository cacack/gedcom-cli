package cli

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// descPerson is one box of a descendant chart: a descendant or a spouse. A
// repeated person's box has only its xref, name and See, the place they are
// drawn in full.
type descPerson struct {
	XRef   string    `json:"xref"`
	Name   optString `json:"name"`
	Birth  optString `json:"birth"`
	Death  optString `json:"death"`
	Living bool      `json:"living"`
	See    *descRef  `json:"see"`
	person *gedcom.Individual
}

// descRef names a descendant's place on the chart by its d'Aboville number.
type descRef struct {
	Daboville string `json:"daboville"`
}

// descNode is a descendant's place on the chart, numbered as in d'Aboville:
// the person given is 1, their children 1.1, 1.2 and so on, a child of 1.2
// is 1.2.1. A repeat has no families.
type descNode struct {
	No         string `json:"daboville"`
	Generation int    `json:"generation"`
	descPerson
	Families []*descFamily `json:"families"`

	x, width float64      // the box's left edge and width
	hang     []*descGroup // n's children as they hang, from layout
}

// descReport is chart descendants' JSON.
type descReport struct {
	Boxes []*descNode `json:"boxes"`
}

// descFamily is one family of a descendant drawn in full: the other partner,
// nil when the family has none, and the xrefs of the children drawn under it.
type descFamily struct {
	XRef     string      `json:"xref"`
	Spouse   *descPerson `json:"spouse"`
	Children []string    `json:"children"`
	nodes    []*descNode

	spouseX, spouseWidth float64 // the spouse's box
}

func newChartDescendantsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "descendants <file> <xref>",
		Short: "Draw a drop-line chart of a person's descendants as SVG",
		Long: `Draw a drop-line chart of a person's descendants as SVG, on stdout or to -o:
the person at the top, each generation of descendants in its own row below.
--generations N draws ` + generationsBeyond + ` (default 0, all).
The xref may be given without its @ delimiters. The CLI lays the chart out
itself; no Graphviz is needed, and the page is as large as the chart needs.
To make a PDF, convert the SVG with rsvg-convert, or open it in a browser and
print it:

  gedcom chart descendants family.ged @I1@ -o desc.svg && rsvg-convert -f pdf -o desc.pdf desc.svg

A box holds the name as written, then the years of birth and death. The fill
is by SEX: blue for M, pink for F, gray otherwise. Each descendant's box is
numbered as in d'Aboville: the person is 1, their children 1.1, 1.2 and so
on, a child of 1.2 is 1.2.1.

A descendant's spouses sit to their right in FAMS order. The first is joined
by a marriage bar between the two boxes; a later one by a bar above the
boxes. Each marriage's children hang from a sibling bar, with a line down to
each child, and the line to that bar drops from the gap just left of the
spouse's box. Children of a family with no other partner hang from the
descendant's own box, before the marriages' children. Connectors are
horizontal and vertical only. Within a family, children with a birth date
are in birth order among themselves; a child without one keeps their place
in CHIL order.

A descendant reached more than once (descendants marrying each other) is
drawn in full the first time, reading the chart depth first from left to
right, and each later time, as a child or as a spouse, as a dashed box with
the name and "see N", the number of the full entry, without their families.

` + birthChildRule + `

--format json writes the chart's data instead of SVG: "boxes", the
descendants' places in reading order, each with daboville, generation, xref,
name, birth and death (dates as written, null when absent), living, see and
families. daboville is the place's d'Aboville number as a string, such as
"1.2.1"; see is null for a full entry, and for a repeat the full entry's
place, {"daboville": "1.1.1"}, and a repeat has null birth and death and no
families. Each family, one per FAMS in drawing order, has xref, spouse (null,
or xref, name, birth, death, living and see) and children (the xrefs of the
children drawn under it, whose places follow in reading order).

With --redact-living a presumed-living person's box reads Living, with no
dates.

` + linkRule,
		Example: `  gedcom chart descendants family.ged @I1@ -o desc.svg
  gedcom chart descendants family.ged I1 | rsvg-convert -f pdf -o desc.pdf
  gedcom chart descendants --generations 3 --all-links family.ged I1 -o desc.svg
  gedcom --redact-living chart descendants family.ged I1 -o desc.svg
  gedcom chart descendants --format json family.ged I1 | jq '.boxes[] | select(.see != null) | .daboville'`,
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
			if generations < 0 {
				return usageError{fmt.Errorf("invalid --generations %d: want 0 (all) or more", generations)}
			}
			allLinks, err := cmd.Flags().GetBool("all-links")
			if err != nil {
				return err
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
			root := descendantChart(doc, person, generations, allLinks, living)
			if format == formatJSON {
				return writeChart(cmd, args[0], func(w io.Writer) error { return writeJSON(w, descReport{Boxes: root.places()}) })
			}
			return writeChart(cmd, args[0], func(w io.Writer) error { return writeDescendantSVG(w, root) })
		},
	}
	cmd.Flags().Int("generations", 0, "draw "+generationsBeyond+"; 0 means all")
	cmd.Flags().Bool("all-links", false, "follow adoptive, foster, step and other non-birth child links too")
	addChartOutputFlag(cmd)
	return cmd
}

// descendantChart is person's descendants as a tree of places, by the rules
// chart descendants' help states.
func descendantChart(doc *gedcom.Document, person *gedcom.Individual, generations int, allLinks bool, living map[*gedcom.Individual]bool) *descNode {
	full := map[*gedcom.Individual]string{} // each descendant's full entry
	var walk func(no string, generation int, i *gedcom.Individual) *descNode
	walk = func(no string, generation int, i *gedcom.Individual) *descNode {
		n := &descNode{No: no, Generation: generation, descPerson: descPersonOf(i, living), Families: []*descFamily{}}
		if see, ok := full[i]; ok {
			n.descPerson = descRepeat(i, living, see)
			return n
		}
		full[i] = no
		k := 0
		for _, fam := range descFamilies(doc, i) {
			f := &descFamily{XRef: fam.XRef, Children: []string{}}
			for _, p := range partners(doc, fam) {
				if p != i {
					s := descPersonOf(p, living)
					f.Spouse = &s
					break
				}
			}
			if generations == 0 || generation < generations {
				for _, child := range birthOrder(descChildren(doc, fam, allLinks)) {
					k++
					c := walk(no+"."+strconv.Itoa(k), generation+1, child)
					f.nodes = append(f.nodes, c)
					f.Children = append(f.Children, child.XRef)
				}
			}
			n.Families = append(n.Families, f)
		}
		return n
	}
	root := walk("1", 0, person)
	// A spouse who is a descendant drawn in full refers to that place.
	for _, n := range root.places() {
		for _, f := range n.Families {
			if s := f.Spouse; s != nil {
				if see, ok := full[s.person]; ok {
					r := descRepeat(s.person, living, see)
					f.Spouse = &r
				}
			}
		}
	}
	return root
}

// descPersonOf is i's box in full.
func descPersonOf(i *gedcom.Individual, living map[*gedcom.Individual]bool) descPerson {
	return descPerson{XRef: i.XRef, Name: optString(i.FullName()), Birth: eventDate(i.BirthEvent()), Death: eventDate(i.DeathEvent()), Living: living[i], person: i}
}

// descRepeat is i's box where it repeats the full entry at see.
func descRepeat(i *gedcom.Individual, living map[*gedcom.Individual]bool, see string) descPerson {
	return descPerson{XRef: i.XRef, Name: optString(i.FullName()), Living: living[i], See: &descRef{Daboville: see}, person: i}
}

// descFamilies are i's families as a partner, in FAMS order, those with no
// other partner first.
func descFamilies(doc *gedcom.Document, i *gedcom.Individual) []*gedcom.Family {
	fams := i.FamiliesAsSpouse(doc)
	slices.SortStableFunc(fams, func(a, b *gedcom.Family) int {
		return len(partners(doc, a)) - len(partners(doc, b))
	})
	return fams
}

// descChildren are fam's children in CHIL order: with allLinks all of them,
// else those whose FAMC to fam passes gedcom-go's IsBirthPedigree.
func descChildren(doc *gedcom.Document, fam *gedcom.Family, allLinks bool) []*gedcom.Individual {
	children := fam.ChildrenIndividuals(doc)
	if allLinks {
		return children
	}
	return slices.DeleteFunc(children, func(child *gedcom.Individual) bool {
		return !slices.ContainsFunc(child.ParentLinks(doc), func(l gedcom.ParentLink) bool {
			return l.Family == fam && gedcom.IsBirthPedigree(l.Pedigree)
		})
	})
}

// birthOrder puts the children with a birth date in birth order among
// themselves, by gedcom-go's Date.Compare; a child without one keeps their
// place.
func birthOrder(children []*gedcom.Individual) []*gedcom.Individual {
	var slots []int
	var dated []*gedcom.Individual
	for n, child := range children {
		if d := child.BirthDate(); d != nil && !d.IsPhrase {
			slots = append(slots, n)
			dated = append(dated, child)
		}
	}
	slices.SortStableFunc(dated, func(a, b *gedcom.Individual) int { return a.BirthDate().Compare(b.BirthDate()) })
	for n, slot := range slots {
		children[slot] = dated[n]
	}
	return children
}

// places are n and the places under it, in reading order: depth first, left
// to right.
func (n *descNode) places() []*descNode {
	all := []*descNode{n}
	for _, f := range n.Families {
		for _, c := range f.nodes {
			all = append(all, c.places()...)
		}
	}
	return all
}

// The chart's layout, in SVG user units (pixels).
const (
	descMargin    = 20.0
	descTitle     = 28.0 // the title's band above the boxes
	descPad       = 6.0  // inside a box
	descLine      = 13.0 // a line of text
	descBoxHeight = 2*descPad + 2*descLine
	descMinWidth  = 100.0
	descBoxGap    = 24.0 // between a descendant's box and a spouse's, at least
	descTreeGap   = 16.0 // between neighboring subtrees
	descRowGap    = 44.0 // between rows, below any marriage bars above a row
	descStub      = 14.0 // from a sibling bar down to a child's box
	descBarStep   = 7.0  // between the marriage bars above a row
	descBarInset  = 10.0 // from a box's edge to a marriage bar above it
)

// contour is a subtree's horizontal extent in each row, its own first.
type contour [][2]float64

// add widens c by d shifted dx, row by row.
func (c contour) add(d contour, dx float64) contour {
	for k, span := range d {
		span = [2]float64{span[0] + dx, span[1] + dx}
		if k < len(c) {
			c[k] = [2]float64{min(c[k][0], span[0]), max(c[k][1], span[1])}
		} else {
			c = append(c, span)
		}
	}
	return c
}

// clear is how far right d must move to stand descTreeGap clear of c in
// every row they share; -Inf when they share none.
func (c contour) clear(d contour) float64 {
	shift := math.Inf(-1)
	for k := range min(len(c), len(d)) {
		shift = max(shift, c[k][1]+descTreeGap-d[k][0])
	}
	return shift
}

// boxWidth is the width of a box holding p, after a number for a descendant.
func boxWidth(p *descPerson, no string) float64 {
	name, second := p.lines()
	width := textWidth(name) * 1.1
	if no != "" {
		width += float64(len(no)+2) * pedCharWidth
	}
	return max(descMinWidth, width+2*descPad, textWidth(second)+2*descPad)
}

// lines are a box's name and second line: the years of birth and death, or
// the place of the full entry.
func (p *descPerson) lines() (name, second string) {
	name = string(p.Name)
	if name == "" {
		name = p.XRef
	}
	if p.See != nil {
		return name, "see " + p.See.Daboville
	}
	return name, fanYears(p.person)
}

// descGroup is children hanging from one drop: a marriage's, or those of
// all the families with no other partner.
type descGroup struct {
	fam   *descFamily // nil for the families with no other partner
	nodes []*descNode
	drop  float64
}

// groups are n's children as they hang: the families with no other partner
// together first, then each marriage, with or without children.
func (n *descNode) groups() []*descGroup {
	alone := &descGroup{}
	var groups []*descGroup
	for _, f := range n.Families {
		if f.Spouse == nil {
			alone.nodes = append(alone.nodes, f.nodes...)
		} else {
			groups = append(groups, &descGroup{fam: f, nodes: f.nodes})
		}
	}
	if len(alone.nodes) > 0 {
		groups = append([]*descGroup{alone}, groups...)
	}
	return groups
}

// layout places n's box at 0, its spouses and the subtrees under it, and
// returns its contour. A child's x is relative to n's until place makes it
// absolute. Each group of children is centered under its drop where it can
// be: under n's box for the families with no other partner, else under the
// gap before the spouse's box. When a marriage's children are pushed right,
// the spouse moves right with them, so the drop stays over the middle of the
// sibling bar.
func (n *descNode) layout() contour {
	n.width = boxWidth(&n.descPerson, n.No)
	n.hang = n.groups()
	var below contour
	right := n.width // the right edge of the last box in n's row
	for _, g := range n.hang {
		if g.fam != nil {
			g.fam.spouseWidth = boxWidth(g.fam.Spouse, "")
		}
		if len(g.nodes) == 0 {
			g.fam.spouseX = right + descBoxGap
			right = g.fam.spouseX + g.fam.spouseWidth
			continue
		}
		var block contour
		for k, c := range g.nodes {
			cc := c.layout()
			c.x = 0
			if k > 0 {
				c.x = block.clear(cc)
			}
			block = block.add(cc, c.x)
		}
		first, last := g.nodes[0], g.nodes[len(g.nodes)-1]
		center := (first.x + first.width/2 + last.x + last.width/2) / 2
		g.drop = n.width / 2
		if g.fam != nil {
			g.drop = right + descBoxGap/2
		}
		shift := max(g.drop-center, below.clear(block))
		for _, c := range g.nodes {
			c.x += shift
		}
		below = below.add(block, shift)
		if g.fam != nil {
			g.drop = center + shift
			g.fam.spouseX = 2*g.drop - right
			right = g.fam.spouseX + g.fam.spouseWidth
		}
	}
	return append(contour{{0, right}}, below...)
}

// place makes the x of n's spouses and of the places under n absolute, n's
// own being so.
func (n *descNode) place() {
	for _, g := range n.hang {
		g.drop += n.x
		if g.fam != nil {
			g.fam.spouseX += n.x
		}
		for _, c := range g.nodes {
			c.x += n.x
			c.place()
		}
	}
}

// writeDescendantSVG lays out the chart under root and draws it as an SVG
// document.
func writeDescendantSVG(w io.Writer, root *descNode) error {
	c := root.layout()
	left, right := c[0][0], c[0][1]
	for _, span := range c {
		left, right = min(left, span[0]), max(right, span[1])
	}
	root.x = descMargin - left
	root.place()
	places := root.places()

	// Each row's top: the gap above a row grows with the bars above it.
	rows := len(c)
	above := make([]float64, rows) // marriage bars above each row
	for _, n := range places {
		bars := 0
		for _, f := range n.Families {
			if f.Spouse != nil {
				bars++
			}
		}
		above[n.Generation] = max(above[n.Generation], float64(max(bars-1, 0))*descBarStep)
	}
	tops := make([]float64, rows)
	y := descMargin + descTitle + above[0]
	for k := range tops {
		if k > 0 {
			y += descBoxHeight + descRowGap + above[k]
		}
		tops[k] = y
	}
	width, height := right-left+2*descMargin, y+descBoxHeight+descMargin

	var s strings.Builder
	fmt.Fprintf(&s, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="%[1]s" height="%[2]s" viewBox="0 0 %[1]s %[2]s" font-family="Helvetica, Arial, sans-serif" font-size="10">
`, num(width), num(height))
	title := "Descendant chart"
	if root.Name != "" {
		title += " · " + string(root.Name)
	}
	fmt.Fprintf(&s, "<title>%s</title>\n", svgText(title))
	s.WriteString("<rect width=\"100%\" height=\"100%\" fill=\"#ffffff\"/>\n")
	fmt.Fprintf(&s, "<text x=\"%g\" y=\"%g\" font-size=\"14\" font-weight=\"bold\">%s</text>\n", descMargin, descMargin+14, svgText(title))

	line := func(class, d string) {
		fmt.Fprintf(&s, "<path class=%q d=%q fill=\"none\" stroke=\"#555555\"/>\n", class, d)
	}
	for _, n := range places {
		top := tops[n.Generation]
		prev, bar := n.x+n.width, 0 // the last box's right edge; the bars above
		for _, g := range n.hang {
			f := g.fam
			if f != nil {
				if bar == 0 {
					mid := top + descBoxHeight/2
					line("marriage", fmt.Sprintf("M%s %sH%s", num(prev), num(mid), num(f.spouseX)))
				} else {
					from, to, at := n.x+n.width-descBarInset, f.spouseX+descBarInset, top-float64(bar)*descBarStep
					line("marriage", fmt.Sprintf("M%s %sV%sH%sV%s", num(from), num(top), num(at), num(to), num(top)))
				}
				bar++
				prev = f.spouseX + f.spouseWidth
			}
			if len(g.nodes) == 0 {
				continue
			}
			// The drop leaves n's box for the families with no other
			// partner, else the marriage bar, down to the sibling bar.
			from := top + descBoxHeight
			switch {
			case f == nil:
			case bar == 1:
				from = top + descBoxHeight/2
			default:
				from = top - float64(bar-1)*descBarStep
			}
			childTop := tops[n.Generation+1]
			at := childTop - above[n.Generation+1] - descStub
			line("drop", fmt.Sprintf("M%s %sV%s", num(g.drop), num(from), num(at)))
			first, last := g.nodes[0], g.nodes[len(g.nodes)-1]
			lo, hi := min(g.drop, first.x+first.width/2), max(g.drop, last.x+last.width/2)
			line("siblings", fmt.Sprintf("M%s %sH%s", num(lo), num(at), num(hi)))
			for _, c := range g.nodes {
				line("child", fmt.Sprintf("M%s %sV%s", num(c.x+c.width/2), num(at), num(childTop)))
			}
		}
	}
	for _, n := range places {
		top := tops[n.Generation]
		descBox(&s, "box-"+n.No, n.No, &n.descPerson, n.x, n.width, top)
		k := 0
		for _, g := range n.hang {
			if f := g.fam; f != nil {
				k++
				descBox(&s, fmt.Sprintf("spouse-%s-%d", n.No, k), "", f.Spouse, f.spouseX, f.spouseWidth, top)
			}
		}
	}
	s.WriteString("</svg>\n")
	_, err := io.WriteString(w, s.String())
	return err
}

// descBox draws p's box, numbered no unless no is "", at x and top.
func descBox(s *strings.Builder, id, no string, p *descPerson, x, width, top float64) {
	style := fmt.Sprintf("fill=%q stroke=\"#555555\"", fill(p.person.Sex))
	if p.See != nil {
		style = "fill=\"#ffffff\" stroke=\"#555555\" stroke-dasharray=\"4 3\""
	}
	fmt.Fprintf(s, "<g id=%q>\n<title>%s</title>\n", id, svgText(p.XRef))
	fmt.Fprintf(s, "<rect x=\"%s\" y=\"%s\" width=\"%s\" height=\"%s\" rx=\"4\" %s/>\n", num(x), num(top), num(width), num(descBoxHeight), style)
	name, second := p.lines()
	y := top + descPad + 10
	fmt.Fprintf(s, "<text x=\"%s\" y=\"%s\" font-weight=\"bold\">%s</text>\n", num(x+descPad), num(y), svgText(name))
	if no != "" {
		fmt.Fprintf(s, "<text x=\"%s\" y=\"%s\" text-anchor=\"end\" fill=\"#666666\">%s</text>\n", num(x+width-descPad), num(y), svgText(no))
	}
	if second != "" {
		italic := ""
		if p.See != nil {
			italic = ` font-style="italic"`
		}
		fmt.Fprintf(s, "<text x=\"%s\" y=\"%s\"%s>%s</text>\n", num(x+descPad), num(y+descLine), italic, svgText(second))
	}
	s.WriteString("</g>\n")
}
