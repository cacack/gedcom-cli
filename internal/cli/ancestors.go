package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// relativeRow is one person reached by ancestors or descendants: list indi's
// row with the generation it was reached in first.
type relativeRow struct {
	Generation int `json:"generation"`
	indiRow
	*evidence
}

func (r relativeRow) fields() []string {
	return append(append([]string{strconv.Itoa(r.Generation)}, r.indiRow.fields()...), r.evidence.fields()...)
}

// evidence is what ancestors --evidence adds to a row, by the rules of
// evidenceRule. A nil *evidence adds no fields and, embedded in a row, no JSON
// keys. The counts are nil on a row that repeats an earlier one.
type evidence struct {
	CitationCount      *int      `json:"citation_count"`
	RatedCitationCount *int      `json:"rated_citation_count"`
	Family             optString `json:"family"`
	Pedigree           optString `json:"pedigree"`
	LinkStatus         optString `json:"link_status"`
}

func (e *evidence) fields() []string {
	if e == nil {
		return nil
	}
	return []string{optionalInt(e.CitationCount), optionalInt(e.RatedCitationCount), string(e.Family), string(e.Pedigree), string(e.LinkStatus)}
}

// ratingTags are the extension subtags a citation must all carry for
// ancestors --evidence to count it as rated.
var ratingTags = []string{"_SOURCE_QUALITY", "_INFORMANT_TYPE", "_EVIDENCE_TYPE"}

// evidenceRule is the paragraph of ancestors' help on --evidence.
const evidenceRule = `--evidence adds five fields at the end of each row, after --number
ahnentafel's see N field (JSON keys in parentheses): the number of source
citations on the person's record itself, its level-1 SOUR lines, not those
under an event or name (citation_count); how many of those carry all of
_SOURCE_QUALITY, _INFORMANT_TYPE and _EVIDENCE_TYPE directly beneath the
SOUR (rated_citation_count); and the person's own parent link: the xref of
the family of the first FAMC, in file order, that the walk follows, a birth
link unless --all-links is given, with its PEDI and STAT as written (family,
pedigree, link_status), all empty (JSON null) when there is none. It only
counts; it does not score. With --number ahnentafel, a "see N" row repeats
none of it, as it repeats no dates: every field is empty (JSON null), so a
sum over the rows counts each person once.`

// evidenceOf is i's row of evidence, by the rules of evidenceRule. allLinks
// is --all-links.
func evidenceOf(doc *gedcom.Document, i *gedcom.Individual, allLinks bool) *evidence {
	citations, rated := len(i.SourceCitations), 0
	for _, c := range i.SourceCitations {
		if hasRatingTags(c) {
			rated++
		}
	}
	e := &evidence{CitationCount: &citations, RatedCitationCount: &rated}
	if link := followedFAMC(doc, i, allLinks); link != nil {
		e.Family, e.Pedigree, e.LinkStatus = optString(link.FamilyXRef), optString(link.Pedigree), optString(link.Status)
	}
	return e
}

// hasRatingTags reports whether c carries every one of ratingTags as a
// direct subtag (level 1, relative to the SOUR line).
func hasRatingTags(c *gedcom.SourceCitation) bool {
	for _, want := range ratingTags {
		if !slices.ContainsFunc(c.Tags, func(t *gedcom.Tag) bool { return t != nil && t.Level == 1 && t.Tag == want }) {
			return false
		}
	}
	return true
}

// followedFAMC is i's first FAMC that gedcom-go's ParentLinks follows,
// passing IsBirthPedigree unless allLinks; nil when there is none.
func followedFAMC(doc *gedcom.Document, i *gedcom.Individual, allLinks bool) *gedcom.FamilyLink {
	for _, p := range i.ParentLinks(doc) {
		if !allLinks && !gedcom.IsBirthPedigree(p.Pedigree) {
			continue
		}
		for k := range i.ChildInFamilies {
			if link := &i.ChildInFamilies[k]; link.FamilyXRef == p.Family.XRef && link.Pedigree == p.Pedigree {
				return link
			}
		}
	}
	return nil
}

// linkRule is the rule ancestors, descendants and relatives share, and say in
// their help, for a family link only one side records: gedcom-go's
// reciprocal-link rule (Individual.IsSpouseIn).
const linkRule = `A family link counts only when both sides record it: the person's FAMS or
FAMC names the family, and the family names the person as HUSB, WIFE or
CHIL. A link only one side records is not followed.`

// walkFunc is a generational walk from gedcom-go, such as
// Document.AncestorsWithGenerations.
type walkFunc func(doc *gedcom.Document, xref string, maxGenerations int) []gedcom.Relative

// birthPedigree and nonBirthLink are gedcom-go's IsBirthPedigree, as the help
// of ancestors and descendants words it.
const (
	birthPedigree = "PEDI BIRTH (in any case) or no PEDI"
	nonBirthLink  = "an ADOPTED, FOSTER, SEALING, OTHER or other link"
)

// birthLinkRule is the rule ancestors says in its help for a parent family the
// person is not a birth child of: gedcom-go's BirthAncestorsWithGenerations.
const birthLinkRule = `Only birth links are followed: a parent family counts when the child's FAMC
to it has ` + birthPedigree + `. A parent reached only through
` + nonBirthLink + `, such as a step-parent, is
left out, and so are that parent's ancestors. A parent reached through both a
birth and a non-birth link is kept. --all-links follows every parent family,
whatever its PEDI.`

// ahnentafelRule is the paragraph of ancestors' help on --number ahnentafel.
const ahnentafelRule = `--number ahnentafel numbers the rows as an Ahnentafel: the person given is
listed as 1, the father of n is 2n and the mother 2n+1. The number is the
first field (JSON key number) and rows are in number order. A person's
parents are the husband and wife of their first birth family in FAMC order.
An unknown ancestor leaves a gap: neither their number nor their ancestors'
numbers are listed. An ancestor reached by more than one path is listed in
full at the lowest number; each higher number is a row with their xref and
name, no dates, and a last field "see N" naming that lowest number (JSON
see: {"number": N}, null on other rows), and their ancestors are numbered under N
only. --all-links cannot be given with it.`

// maxAhnentafelGenerations is the deepest generation whose numbers fit an
// int (62 where int is 64 bits): generation k holds 2^k to 2^(k+1)-1.
const maxAhnentafelGenerations = strconv.IntSize - 2

func newAncestorsCmd() *cobra.Command {
	cmd := newWalkCmd("ancestors", "parents", "grandparents", "parent",
		"the husband before the wife, and several parent families in file order.\n\n"+birthLinkRule,
		(*gedcom.Document).BirthAncestorsWithGenerations,
		(*gedcom.Document).AncestorsWithGenerations)
	cmd.Long += "\n\n" + ahnentafelRule + "\n\n" + evidenceRule
	cmd.Example += "\n  gedcom ancestors --number ahnentafel --generations 4 family.ged @I1@" +
		"\n  gedcom ancestors --evidence --format json family.ged @I1@ | jq '.ancestors[] | select(.rated_citation_count == 0)'"
	cmd.Flags().String("number", "", "number the rows: ahnentafel lists the person as 1, the father of n as 2n and the mother 2n+1")
	cmd.Flags().Bool("evidence", false, "add each person's citation count, rated citation count and followed FAMC with its PEDI and STAT")
	list := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		number, err := cmd.Flags().GetString("number")
		if err != nil {
			return err
		}
		switch number {
		case "":
			return list(cmd, args)
		case "ahnentafel":
		default:
			return usageError{fmt.Errorf("invalid --number %q: want ahnentafel", number)}
		}
		if allLinks, _ := cmd.Flags().GetBool("all-links"); allLinks {
			return usageError{errors.New("--number ahnentafel follows birth links only; it cannot be given with --all-links")}
		}
		w, err := readWalk(cmd, args)
		if err != nil {
			return err
		}
		rows, err := ahnentafelRows(w.doc, w.living, w.person, w.generations, w.evidenceOf)
		if err != nil {
			return err
		}
		return w.write(cmd, rows)
	}
	return cmd
}

// ahnentafelRow is one row of ancestors --number ahnentafel: a relativeRow
// with its Ahnentafel number, and for an ancestor already listed at a lower
// number, that number.
type ahnentafelRow struct {
	Ahnentafel int `json:"number"`
	relativeRow
	See *numberRef `json:"see"`
}

// numberRef names a row of a numbered report by its number.
type numberRef struct {
	Number int `json:"number"`
}

// fields puts --evidence's fields after the "see N" field, so that it stays
// the last field of ancestors --number ahnentafel's own.
func (r ahnentafelRow) fields() []string {
	see := ""
	if r.See != nil {
		see = "see " + strconv.Itoa(r.See.Number)
	}
	fields := append([]string{strconv.Itoa(r.Ahnentafel), strconv.Itoa(r.Generation)}, r.indiRow.fields()...)
	return append(append(fields, see), r.evidence.fields()...)
}

// ahnentafelRows are person and their ancestors to generations (0 is all) in
// Ahnentafel order, by the rules of ahnentafelRule. The walk is breadth-first
// in number order, so an ancestor is first reached at their lowest number.
// evidenceOf gives each row's --evidence fields.
func ahnentafelRows(doc *gedcom.Document, living map[*gedcom.Individual]bool, person *gedcom.Individual, generations int, evidenceOf func(*gedcom.Individual) *evidence) ([]row, error) {
	type numbered struct {
		no         int
		generation int
		who        *gedcom.Individual
	}
	first := map[*gedcom.Individual]int{person: 1}
	rows := []row{ahnentafelRow{Ahnentafel: 1, relativeRow: relativeRow{indiRow: indiRowOf(person, living[person]), evidence: evidenceOf(person)}}}
	queue := []numbered{{1, 0, person}}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n.generation == generations && generations != 0 {
			continue
		}
		father, mother, _ := birthParents(doc, n.who)
		if (father != nil || mother != nil) && n.generation == maxAhnentafelGenerations {
			return nil, fmt.Errorf("%s has ancestors beyond generation %d, too deep to number; give --generations %[2]d or fewer", person.XRef, maxAhnentafelGenerations)
		}
		for k, parent := range []*gedcom.Individual{father, mother} {
			if parent == nil {
				continue
			}
			p := numbered{2*n.no + k, n.generation + 1, parent}
			r := ahnentafelRow{Ahnentafel: p.no, relativeRow: relativeRow{Generation: p.generation, indiRow: indiRowOf(parent, living[parent]), evidence: evidenceOf(parent)}}
			if no, ok := first[parent]; ok {
				r.Birth, r.Death, r.See = "", "", &numberRef{Number: no}
				if r.evidence != nil {
					r.evidence = &evidence{}
				}
				rows = append(rows, r)
				continue
			}
			first[parent] = p.no
			rows = append(rows, r)
			queue = append(queue, p)
		}
	}
	return rows, nil
}

// newWalkCmd builds ancestors or descendants: the two differ only in the
// words of their help and the library walks they call. link names the
// relative a non-birth link leads to, for --all-links' usage. rules is the
// help's paragraph on the order of rows and any rule of the walk's own. birth
// is the walk by default and all the walk under --all-links.
func newWalkCmd(name, first, second, link, rules string, birth, all walkFunc) *cobra.Command {
	cmd := &cobra.Command{
		Use:   name + " <file> <xref>",
		Short: fmt.Sprintf("List a person's %s by generation: %s, %s and on", name, first, second),
		Long: fmt.Sprintf(`List a person's %[1]s, one per line, by generation: 1 is %[2]s,
2 is %[3]s, and so on. The person given is not listed. --generations N
lists %[6]s (default 0, all). The xref may be given without its
@ delimiters.

Text output is tab-separated with no header. The fields, which are also the
JSON keys, are generation, xref, name, birth, death and living: the fields of
'gedcom list indi' with the generation first. --format json lists the rows
under "%[1]s".

Rows are ordered by generation, then in gedcom-go's order within it:
%[4]s

A person reached by more than one path (pedigree collapse, such as a cousin
marriage) is listed once, at the generation of the shortest path.

%[5]s`, name, first, second, rules, linkRule, generationsBeyond),
		Example: fmt.Sprintf(`  gedcom %[1]s family.ged @I1@
  gedcom %[1]s --generations 3 family.ged I1
  gedcom %[1]s --all-links family.ged @I1@
  gedcom %[1]s --format json family.ged @I1@ | jq '.%[1]s[] | select(.generation == 2)'`, name),
		Args: exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := readWalk(cmd, args)
			if err != nil {
				return err
			}
			walk := birth
			if w.allLinks {
				walk = all
			}
			return w.write(cmd, relativeRows(w.doc, w.living, walk(w.doc, w.person.XRef, w.generations), w.evidenceOf))
		},
	}
	cmd.Flags().Int("generations", 0, "list "+generationsBeyond+"; 0 means all")
	cmd.Flags().Bool("all-links", false, "follow adoptive, foster, step and other non-birth "+link+" links too")
	return cmd
}

// generationsBeyond is what --generations N counts, in the words of every
// command's help that has it: the person given is generation 0.
const generationsBeyond = "N generations beyond the person"

// walkInput is what ancestors and descendants read from their flags and
// arguments: the output format, --generations, --all-links, ancestors'
// --evidence (false for descendants, which has no such flag), the document,
// who is presumed living, and the person to walk from.
type walkInput struct {
	format      string
	generations int
	allLinks    bool
	evidence    bool
	doc         *gedcom.Document
	living      map[*gedcom.Individual]bool
	person      *gedcom.Individual
}

// evidenceOf is i's --evidence fields, nil without --evidence.
func (w walkInput) evidenceOf(i *gedcom.Individual) *evidence {
	if !w.evidence {
		return nil
	}
	return evidenceOf(w.doc, i, w.allLinks)
}

func readWalk(cmd *cobra.Command, args []string) (walkInput, error) {
	format, err := outputFormat(cmd)
	if err != nil {
		return walkInput{}, err
	}
	generations, err := cmd.Flags().GetInt("generations")
	if err != nil {
		return walkInput{}, err
	}
	if generations < 0 {
		return walkInput{}, usageError{fmt.Errorf("invalid --generations %d: want 0 (all) or more", generations)}
	}
	doc, living, err := openDocument(cmd, args[0])
	if err != nil {
		return walkInput{}, err
	}
	found, err := findRecords(doc, args[1:])
	if err != nil {
		return walkInput{}, err
	}
	xref := found[0].XRef
	person := doc.GetIndividual(xref)
	if person == nil {
		return walkInput{}, fmt.Errorf("%s is not an individual", xref)
	}
	allLinks, _ := cmd.Flags().GetBool("all-links")
	evidence, _ := cmd.Flags().GetBool("evidence")
	return walkInput{format, generations, allLinks, evidence, doc, living, person}, nil
}

// write writes rows to stdout in w's format. JSON lists them under the
// command's name, "ancestors" or "descendants".
func (w walkInput) write(cmd *cobra.Command, rows []row) error {
	if w.format == formatJSON {
		return writeJSON(cmd.OutOrStdout(), map[string][]row{cmd.Name(): rows})
	}
	return writeRowsText(cmd.OutOrStdout(), rows)
}

// relativeRows maps a walk to rows in the walk's order. The result is never
// nil, so that no relatives is [] in JSON. gedcom-go skips xrefs that are not
// individuals, but only an unexported comment promises it, so a relative that
// does not resolve is skipped here too rather than dereferenced. living is the
// set of individuals presumed living. evidenceOf gives each row's --evidence
// fields; nil gives none.
func relativeRows(doc *gedcom.Document, living map[*gedcom.Individual]bool, relatives []gedcom.Relative, evidenceOf func(*gedcom.Individual) *evidence) []row {
	rows := make([]row, 0, len(relatives))
	for _, r := range relatives {
		i := doc.GetIndividual(r.XRef)
		if i == nil {
			continue
		}
		var e *evidence
		if evidenceOf != nil {
			e = evidenceOf(i)
		}
		rows = append(rows, relativeRow{Generation: r.Generation, indiRow: indiRowOf(i, living[i]), evidence: e})
	}
	return rows
}
