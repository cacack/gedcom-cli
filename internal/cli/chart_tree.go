package cli

import (
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// splinesValues are the values of Graphviz's splines attribute that
// --splines passes through.
var splinesValues = []string{"polyline", "ortho", "spline", "curved", "line", "none", "true", "false"}

// sexFills are the box fills by SEX; any other value is otherFill.
var sexFills = map[string]string{"M": "#cfe2f3", "F": "#f4cccc"}

const otherFill = "#eeeeee"

// treeChart is a file's people numbered by generation, as chart tree draws
// them.
type treeChart struct {
	gen       map[*gedcom.Individual]int
	people    []*gedcom.Individual // in file order
	families  []treeFamily         // in file order
	conflicts []treeConflict
	living    map[*gedcom.Individual]bool
}

// treeFamily is a family point: its partners' edges go into it and its
// children's come out of it. gen is the generation the point sits below.
type treeFamily struct {
	fam      *gedcom.Family
	gen      int
	partners []*gedcom.Individual
	children []*gedcom.Individual
}

// treeConflict is a family link that contradicts the numbering: a partner not
// in the family's generation, or a child not in the one below it.
type treeConflict struct {
	Family     string `json:"family"`
	Role       string `json:"role"`
	XRef       string `json:"xref"`
	Generation int    `json:"generation"`
	Expected   int    `json:"expected"`
}

// treeRow is a generation's row: its number and the span of its birth years,
// the 10th to the 90th percentile; BornFrom and BornTo are nil when no one in
// the row has a birth year.
type treeRow struct {
	Generation int  `json:"generation"`
	BornFrom   *int `json:"born_from"`
	BornTo     *int `json:"born_to"`
}

// treeFamilyJSON is a family in chart tree's JSON.
type treeFamilyJSON struct {
	XRef       string   `json:"xref"`
	Generation int      `json:"generation"`
	Partners   []string `json:"partners"`
	Children   []string `json:"children"`
}

// treeReport is chart tree's JSON.
type treeReport struct {
	Home        string           `json:"home"`
	Generations []treeRow        `json:"generations"`
	People      []relativeRow    `json:"people"`
	Families    []treeFamilyJSON `json:"families"`
	Conflicts   []treeConflict   `json:"conflicts"`
}

func newChartTreeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tree <file>",
		Short: "Write a file's whole family tree as a DOT graph, one row per generation",
		Long: `Write every person in the file as a Graphviz DOT graph, on stdout or to -o,
with one row per generation. Render it with Graphviz:

  gedcom chart tree family.ged --home @I1@ | dot -Tsvg -o tree.svg

Each person is a box: their name as written, then their birth and death
years. The fill is by SEX: blue for M, pink for F, gray otherwise. Each
family is a small point: its partners' edges go into it and its children's
come out of it, so children hang from the couple, not from one parent.

The generation rule: the home person, --home, is generation 0. Without
--home, generation 0 is the first individual in the file. From there,
partners are in the same generation, parents one above (-1), children one
below (+1), and siblings in the same. Parent, child and sibling links are
followed first; a partner link numbers only someone no such link reaches, so
a partner who is also a relative keeps the generation of the blood link. A
person reached by several paths keeps the generation of the first reached.

People not connected to the home person are numbered the same way from the
first of them in the file, then shifted so their birth years line up with
the rows: by the median of how far each one's row is from the home group's
row whose median birth year is nearest theirs. A group with no birth years,
or a file whose home group has none, keeps its own numbering from 0.

Every generation is pinned to its own row, and a family's point sits on a
row between its partners' and its children's: below its first partner
(HUSB, else WIFE), or above its first child when it has no partner. Each
row is labeled with its generation and the span of its birth years, the
10th to the 90th percentile, as "Generation -3 · born c. 1880–1913". A year
is the year of the date in the Gregorian calendar.

A family link that contradicts the numbering, such as a marriage across
generations or a data error, is drawn anyway, and each one is listed on
stderr as a warning naming the family, the partner or child, and the
generation the numbering expected.

--splines is passed to Graphviz's splines attribute: polyline (the default)
renders a few thousand people in seconds; ortho draws elbow connectors but
is very slow on a large file.

--format json writes the graph's data instead of DOT: "home", the home
person's xref; "generations", each row's generation, born_from and born_to
(null without birth years); "people", the keys of 'gedcom list indi' with
generation; "families", each family's xref, generation (the row its point
sits below), partners and children; and "conflicts", the warnings, each
with family, role (partner or child), xref, generation and expected.

With --redact-living a presumed-living person's box reads Living, with no
dates. To chart a branch, cut it first with 'gedcom extract'.

` + linkRule,
		Example: `  gedcom chart tree family.ged --home @I1@ | dot -Tsvg -o tree.svg
  gedcom chart tree family.ged --home I1 -o tree.dot && dot -Tpdf tree.dot -o tree.pdf
  gedcom --redact-living chart tree family.ged --home I1 --splines ortho | dot -Tsvg -o tree.svg
  gedcom chart tree --format json family.ged --home I1 | jq '.conflicts'`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			splines, err := cmd.Flags().GetString("splines")
			if err != nil {
				return err
			}
			if !slices.Contains(splinesValues, splines) {
				return usageError{fmt.Errorf("invalid --splines %q: want one of %s", splines, strings.Join(splinesValues, ", "))}
			}
			homeXRef, err := cmd.Flags().GetString("home")
			if err != nil {
				return err
			}
			doc, living, err := openDocument(cmd, args[0])
			if err != nil {
				return err
			}
			home, err := chartHome(doc, homeXRef)
			if err != nil {
				return err
			}
			chart := newTreeChart(doc, home, living)
			for _, c := range chart.conflicts {
				fmt.Fprintf(cmd.ErrOrStderr(), "gedcom: warning: %s %s %s is in generation %d, not %d\n", c.Family, c.Role, c.XRef, c.Generation, c.Expected)
			}
			return writeChart(cmd, args[0], func(w io.Writer) error {
				if format == formatJSON {
					return writeJSON(w, chart.report(home))
				}
				_, err := io.WriteString(w, chart.dot(splines))
				return err
			})
		},
	}
	cmd.Flags().String("home", "", "the person in generation 0 (default: the first individual in the file)")
	cmd.Flags().String("splines", "polyline", "Graphviz's splines attribute: "+strings.Join(splinesValues, ", "))
	addChartOutputFlag(cmd)
	return cmd
}

// chartHome is the individual xref names, or the file's first individual when
// xref is empty; nil for a file with no individuals.
func chartHome(doc *gedcom.Document, xref string) (*gedcom.Individual, error) {
	if xref == "" {
		if people := doc.Individuals(); len(people) > 0 {
			return people[0], nil
		}
		return nil, nil
	}
	records, err := findRecords(doc, []string{xref})
	if err != nil {
		return nil, err
	}
	home, ok := records[0].GetIndividual()
	if !ok {
		return nil, fmt.Errorf("--home %s is a %s record, not an individual", records[0].XRef, records[0].Type)
	}
	return home, nil
}

// newTreeChart numbers everyone in doc by generation from home, and the
// families and conflicts that follow from it.
func newTreeChart(doc *gedcom.Document, home *gedcom.Individual, living map[*gedcom.Individual]bool) *treeChart {
	c := &treeChart{gen: map[*gedcom.Individual]int{}, people: doc.Individuals(), living: living}
	if home == nil {
		return c
	}
	main := numberGroup(doc, home, c.gen)
	years := c.medianYears(main)
	for _, i := range c.people {
		if _, ok := c.gen[i]; !ok {
			c.align(numberGroup(doc, i, c.gen), years)
		}
	}
	for _, fam := range doc.Families() {
		f := treeFamily{fam: fam, partners: partners(doc, fam), children: fam.ChildrenIndividuals(doc)}
		switch {
		case len(f.partners) > 0:
			f.gen = c.gen[f.partners[0]]
		case len(f.children) > 0:
			f.gen = c.gen[f.children[0]] - 1
		default:
			continue
		}
		for _, p := range f.partners {
			c.check(fam, "partner", p, f.gen)
		}
		for _, child := range f.children {
			c.check(fam, "child", child, f.gen+1)
		}
		c.families = append(c.families, f)
	}
	return c
}

// partners are fam's HUSB and WIFE, those the reciprocal-link rule counts.
func partners(doc *gedcom.Document, fam *gedcom.Family) []*gedcom.Individual {
	var found []*gedcom.Individual
	for _, p := range []*gedcom.Individual{fam.HusbandIndividual(doc), fam.WifeIndividual(doc)} {
		if p != nil {
			found = append(found, p)
		}
	}
	return found
}

// numberGroup numbers start 0 and everyone connected to it, in gen, by the
// generation rule chart tree's help states, and returns them. Each round
// follows parent, child and sibling links as far as they go, then partner
// links one step, to the people the next round starts from.
func numberGroup(doc *gedcom.Document, start *gedcom.Individual, gen map[*gedcom.Individual]int) []*gedcom.Individual {
	reach := func(i *gedcom.Individual, g int, to *[]*gedcom.Individual) {
		if _, ok := gen[i]; !ok {
			gen[i] = g
			*to = append(*to, i)
		}
	}
	var group, frontier []*gedcom.Individual
	reach(start, 0, &frontier)
	for len(frontier) > 0 {
		round := frontier
		for n := 0; n < len(round); n++ {
			p := round[n]
			for _, fam := range p.FamiliesAsChild(doc) {
				for _, parent := range partners(doc, fam) {
					reach(parent, gen[p]-1, &round)
				}
				for _, sibling := range fam.ChildrenIndividuals(doc) {
					reach(sibling, gen[p], &round)
				}
			}
			for _, fam := range p.FamiliesAsSpouse(doc) {
				for _, child := range fam.ChildrenIndividuals(doc) {
					reach(child, gen[p]+1, &round)
				}
			}
		}
		group = append(group, round...)
		frontier = nil
		for _, p := range round {
			for _, fam := range p.FamiliesAsSpouse(doc) {
				for _, partner := range partners(doc, fam) {
					reach(partner, gen[p], &frontier)
				}
			}
		}
	}
	return group
}

// medianYears is the median birth year of each generation of group that has
// birth years.
func (c *treeChart) medianYears(group []*gedcom.Individual) map[int]int {
	byGen := map[int][]int{}
	for _, i := range group {
		if y, ok := birthYear(i); ok {
			byGen[c.gen[i]] = append(byGen[c.gen[i]], y)
		}
	}
	medians := map[int]int{}
	for g, ys := range byGen {
		medians[g] = percentile(ys, 0.5)
	}
	return medians
}

// align shifts group's generations so its birth years line up with the rows
// whose median birth years are years, as chart tree's help states.
func (c *treeChart) align(group []*gedcom.Individual, years map[int]int) {
	if len(years) == 0 {
		return
	}
	gens := slices.Sorted(maps.Keys(years))
	var shifts []int
	for _, i := range group {
		y, ok := birthYear(i)
		if !ok {
			continue
		}
		nearest := gens[0]
		for _, g := range gens[1:] {
			if abs(years[g]-y) < abs(years[nearest]-y) {
				nearest = g
			}
		}
		shifts = append(shifts, nearest-c.gen[i])
	}
	if len(shifts) == 0 {
		return
	}
	shift := percentile(shifts, 0.5)
	for _, i := range group {
		c.gen[i] += shift
	}
}

// check records a conflict when person, a partner or child of fam, is not in
// generation want.
func (c *treeChart) check(fam *gedcom.Family, role string, person *gedcom.Individual, want int) {
	if got := c.gen[person]; got != want {
		c.conflicts = append(c.conflicts, treeConflict{Family: fam.XRef, Role: role, XRef: person.XRef, Generation: got, Expected: want})
	}
}

// rows are the generations from the first row of people or family points to
// the last, each with its birth-year span.
func (c *treeChart) rows() []treeRow {
	if len(c.people) == 0 {
		return nil
	}
	lo, hi := math.MaxInt, math.MinInt
	years := map[int][]int{}
	for _, i := range c.people {
		g := c.gen[i]
		lo, hi = min(lo, g), max(hi, g)
		if y, ok := birthYear(i); ok {
			years[g] = append(years[g], y)
		}
	}
	for _, f := range c.families {
		lo, hi = min(lo, f.gen), max(hi, f.gen)
	}
	rows := make([]treeRow, 0, hi-lo+1)
	for g := lo; g <= hi; g++ {
		row := treeRow{Generation: g}
		if ys := years[g]; len(ys) > 0 {
			from, to := percentile(ys, 0.1), percentile(ys, 0.9)
			row.BornFrom, row.BornTo = &from, &to
		}
		rows = append(rows, row)
	}
	return rows
}

// label is the row's label: its generation and birth-year span.
func (r treeRow) label() string {
	label := "Generation " + strconv.Itoa(r.Generation)
	switch {
	case r.BornFrom == nil:
		return label
	case *r.BornFrom == *r.BornTo:
		return fmt.Sprintf("%s · born c. %d", label, *r.BornFrom)
	default:
		return fmt.Sprintf("%s · born c. %d–%d", label, *r.BornFrom, *r.BornTo)
	}
}

// dot is the chart as a DOT graph. Each generation g is two ranks on an
// invisible spine: its row of people, labeled, then the family points that
// sit below it.
func (c *treeChart) dot(splines string) string {
	var b strings.Builder
	b.WriteString("digraph tree {\n")
	fmt.Fprintf(&b, "  newrank=true;\n  splines=%s;\n  ranksep=0.3;\n", splines)
	b.WriteString("  node [shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=10];\n")
	b.WriteString("  edge [arrowhead=none];\n")

	rows := c.rows()
	byGen := map[int][]string{}
	for _, i := range c.people {
		byGen[c.gen[i]] = append(byGen[c.gen[i]], dotString(i.XRef))
	}
	famsByGen := map[int][]string{}
	for _, f := range c.families {
		famsByGen[f.gen] = append(famsByGen[f.gen], dotString(f.fam.XRef))
	}
	var spine []string
	for _, row := range rows {
		people, fams := rowID(row.Generation, "people"), rowID(row.Generation, "families")
		fmt.Fprintf(&b, "  %s [shape=plaintext, style=\"\", label=%s];\n", people, dotString(row.label()))
		fmt.Fprintf(&b, "  %s [shape=point, style=invis];\n", fams)
		spine = append(spine, people, fams)
	}
	if len(spine) > 1 {
		fmt.Fprintf(&b, "  %s [style=invis];\n", strings.Join(spine, " -> "))
	}
	for _, row := range rows {
		g := row.Generation
		fmt.Fprintf(&b, "  { rank=same; %s; }\n", strings.Join(append([]string{rowID(g, "people")}, byGen[g]...), "; "))
		fmt.Fprintf(&b, "  { rank=same; %s; }\n", strings.Join(append([]string{rowID(g, "families")}, famsByGen[g]...), "; "))
	}
	for _, i := range c.people {
		fmt.Fprintf(&b, "  %s [label=%s, fillcolor=%q];\n", dotString(i.XRef), boxLabel(i), fill(i.Sex))
	}
	for _, f := range c.families {
		id := dotString(f.fam.XRef)
		fmt.Fprintf(&b, "  %s [shape=point, width=0.08, label=\"\"];\n", id)
		for _, p := range f.partners {
			fmt.Fprintf(&b, "  %s -> %s;\n", dotString(p.XRef), id)
		}
		for _, child := range f.children {
			fmt.Fprintf(&b, "  %s -> %s;\n", id, dotString(child.XRef))
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// rowID is the DOT id of a spine node of generation g, which no xref can be.
func rowID(g int, part string) string {
	return dotString(fmt.Sprintf("generation %d %s", g, part))
}

// boxLabel is a person's box: name, then birth–death years. A redacted
// person has no events, so their box reads Living alone.
func boxLabel(i *gedcom.Individual) string {
	birth, hasBirth := birthYear(i)
	death, hasDeath := eventYear(i.DeathDate())
	if !hasBirth && !hasDeath {
		return dotString(i.FullName())
	}
	years := "–"
	if hasBirth {
		years = strconv.Itoa(birth) + years
	}
	if hasDeath {
		years += strconv.Itoa(death)
	}
	return dotString(i.FullName(), years)
}

// fill is the box fill for a SEX value.
func fill(sex string) string {
	if f, ok := sexFills[sex]; ok {
		return f
	}
	return otherFill
}

// report is the chart as chart tree's JSON.
func (c *treeChart) report(home *gedcom.Individual) treeReport {
	r := treeReport{Generations: c.rows(), People: []relativeRow{}, Families: []treeFamilyJSON{}, Conflicts: c.conflicts}
	if r.Generations == nil {
		r.Generations = []treeRow{}
	}
	if r.Conflicts == nil {
		r.Conflicts = []treeConflict{}
	}
	if home != nil {
		r.Home = home.XRef
	}
	for _, i := range c.people {
		r.People = append(r.People, relativeRow{Generation: c.gen[i], indiRow: indiRowOf(i, c.living[i])})
	}
	for _, f := range c.families {
		r.Families = append(r.Families, treeFamilyJSON{XRef: f.fam.XRef, Generation: f.gen, Partners: individualXRefs(f.partners), Children: individualXRefs(f.children)})
	}
	return r
}

// individualXRefs is the xrefs of people; never nil, so that none is [] in JSON.
func individualXRefs(people []*gedcom.Individual) []string {
	xrefs := make([]string, 0, len(people))
	for _, i := range people {
		xrefs = append(xrefs, i.XRef)
	}
	return xrefs
}

// birthYear is the year of i's birth date, as eventYear reads it.
func birthYear(i *gedcom.Individual) (int, bool) {
	return eventYear(i.BirthDate())
}

// eventYear is the Gregorian year of d, an astronomical year for a B.C. date;
// ok is false for no date, a phrase, or a date gedcom-go cannot convert.
func eventYear(d *gedcom.Date) (year int, ok bool) {
	if d == nil || d.IsPhrase {
		return 0, false
	}
	g, err := d.ToGregorian()
	if err != nil || g.Year == 0 {
		return 0, false
	}
	return gedcom.AstronomicalYear(g.Year, g.IsBC), true
}

// percentile is the nearest-rank p-th percentile of values, 0 < p <= 1, which
// must not be empty. values is sorted in place.
func percentile(values []int, p float64) int {
	slices.Sort(values)
	n := int(math.Ceil(p*float64(len(values)))) - 1
	return values[max(n, 0)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
