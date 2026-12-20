package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// birthChildRule is the rule descendants says in its help for a child who is
// not a birth child of the family: gedcom-go's BirthDescendantsWithGenerations.
const birthChildRule = `Only birth links are followed: a child counts when the child's FAMC to the
family has ` + birthPedigree + `. A child linked only through
` + nonBirthLink + `, such as a stepchild, is left
out, and so are descendants reached only through that child. A child with
both a birth and a non-birth link to the same family is kept. --all-links
follows every child, whatever its PEDI.`

// descendantNumberRule is the paragraph of descendants' help on --number.
const descendantNumberRule = `--number register or --number ngsq makes a numbered descendant report. The
person given is listed first, as 1 at generation 0. Then each numbered
person's children are listed in number order, family by family in FAMS order
(families with no other partner first), with a lowercase roman numeral (i,
ii, iii) that starts again for each family; children with a birth date are in
birth order among themselves, and a child without one keeps their place in
CHIL order. Each row has the fields number, carried_forward ("+" when the
person's children are listed under them; JSON true or false),
child_numeral, parent (the number of the person whose child they are),
family (the family's xref), then descendants' fields, then see. ngsq
(the Record system) numbers every descendant in order of listing. register
(the NEHGS Register system) numbers only those carried forward, and anyone
reached more than once; the rest have no number (JSON null). A descendant
reached by more than one path (descendants marrying each other) is listed in
full the first time; each later time is a row with no number and no dates
and a last field "see N" naming their number (JSON see: {"number": N}, null
on other rows). The person given has no child_numeral, parent or family
(JSON null). --generations N lists children down to generation N, so no one at
generation N is carried forward.`

func newDescendantsCmd() *cobra.Command {
	cmd := newWalkCmd("descendants", "children", "grandchildren", "child",
		"children in the file order of their families, then of the CHIL lines.\n\n"+birthChildRule,
		(*gedcom.Document).BirthDescendantsWithGenerations,
		(*gedcom.Document).DescendantsWithGenerations)
	cmd.Long += "\n\n" + descendantNumberRule
	cmd.Example += "\n  gedcom descendants --number register family.ged @I1@\n  gedcom descendants --number ngsq --generations 3 family.ged I1"
	cmd.Flags().String("number", "", "number the rows as a descendant report: register numbers those with children listed, ngsq every descendant")
	list := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		number, err := cmd.Flags().GetString("number")
		if err != nil {
			return err
		}
		switch number {
		case "":
			return list(cmd, args)
		case "register", "ngsq":
		default:
			return usageError{fmt.Errorf("invalid --number %q: want register or ngsq", number)}
		}
		w, err := readWalk(cmd, args)
		if err != nil {
			return err
		}
		allLinks, err := cmd.Flags().GetBool("all-links")
		if err != nil {
			return err
		}
		return w.write(cmd, descendantReportRows(w.doc, w.living, w.person, w.generations, allLinks, number == "ngsq"))
	}
	return cmd
}

// descendantReportRow is one row of descendants --number: a relativeRow with
// its number in the report, whether its children are carried forward, where
// it is listed as a child, and for a later mention, the number it refers to.
type descendantReportRow struct {
	Number         *int      `json:"number"`
	CarriedForward bool      `json:"carried_forward"`
	ChildNumeral   optString `json:"child_numeral"`
	Parent         *int      `json:"parent"`
	Family         optString `json:"family"`
	relativeRow
	See *numberRef `json:"see"`
}

func (r descendantReportRow) fields() []string {
	carried := ""
	if r.CarriedForward {
		carried = "+"
	}
	see := ""
	if r.See != nil {
		see = "see " + strconv.Itoa(r.See.Number)
	}
	return append(append([]string{optionalInt(r.Number), carried, string(r.ChildNumeral), optionalInt(r.Parent), string(r.Family)},
		r.relativeRow.fields()...), see)
}

// optionalInt is n as text, or "" for nil.
func optionalInt(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// descendantReportRows are person and their descendants to generations (0 is
// all) as a numbered descendant report, by the rules of descendantNumberRule:
// every descendant with ngsq, else the register's numbering.
func descendantReportRows(doc *gedcom.Document, living map[*gedcom.Individual]bool, person *gedcom.Individual, generations int, allLinks, ngsq bool) []row {
	// mention is one listing of a person: the first, or a later one that
	// refers to the first.
	type mention struct {
		who        *gedcom.Individual
		generation int
		parent     int // the parent's mention, -1 for the person given
		family     string
		numeral    int
		first      int // the first mention, for a later one; else -1
		carried    bool
	}
	mentions := []mention{{who: person, parent: -1, first: -1}}
	first := map[*gedcom.Individual]int{person: 0}
	repeated := map[*gedcom.Individual]bool{}
	// Mentions are listed breadth first, so a person's children follow
	// everyone listed before them, in number order.
	for k := 0; k < len(mentions); k++ {
		m := mentions[k]
		if m.first >= 0 || (generations != 0 && m.generation >= generations) {
			continue
		}
		// A doubled FAMS or CHIL line is not a second path: each family and
		// each child in it is listed once under this mention.
		listedFams := map[*gedcom.Family]bool{}
		for _, fam := range descFamilies(doc, m.who) {
			if listedFams[fam] {
				continue
			}
			listedFams[fam] = true
			listed := map[*gedcom.Individual]bool{}
			for _, child := range birthOrder(descChildren(doc, fam, allLinks)) {
				if listed[child] {
					continue
				}
				listed[child] = true
				c := mention{who: child, generation: m.generation + 1, parent: k, family: fam.XRef, numeral: len(listed), first: -1}
				if at, ok := first[child]; ok {
					c.first = at
					repeated[child] = true
				} else {
					first[child] = len(mentions)
				}
				mentions[k].carried = true
				mentions = append(mentions, c)
			}
		}
	}
	// A later mention never gets a number; register numbers a first
	// mention only when carried forward or reached again.
	numbers := make([]*int, len(mentions))
	next := 1
	for k, m := range mentions {
		if m.first < 0 && (k == 0 || ngsq || m.carried || repeated[m.who]) {
			no := next
			numbers[k] = &no
			next++
		}
	}
	rows := make([]row, 0, len(mentions))
	for k, m := range mentions {
		r := descendantReportRow{
			Number:         numbers[k],
			CarriedForward: m.carried,
			Family:         optString(m.family),
			relativeRow:    relativeRow{Generation: m.generation, indiRow: indiRowOf(m.who, living[m.who])},
		}
		if m.parent >= 0 {
			r.ChildNumeral = optString(romanNumeral(m.numeral))
			r.Parent = numbers[m.parent]
		}
		if m.first >= 0 {
			r.Birth, r.Death, r.See = "", "", &numberRef{Number: *numbers[m.first]}
		}
		rows = append(rows, r)
	}
	return rows
}

// romanNumeral is n (1 or more) in lowercase roman numerals: 1 is i, 4 is iv.
func romanNumeral(n int) string {
	var b strings.Builder
	for _, d := range []struct {
		value  int
		symbol string
	}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
		for ; n >= d.value; n -= d.value {
			b.WriteString(d.symbol)
		}
	}
	return b.String()
}
