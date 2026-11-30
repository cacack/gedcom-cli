package cli

import (
	"fmt"
	"strconv"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// relativeRow is one person reached by ancestors or descendants: list indi's
// row with the generation it was reached in first.
type relativeRow struct {
	Generation int `json:"generation"`
	indiRow
}

func (r relativeRow) fields() []string {
	return append([]string{strconv.Itoa(r.Generation)}, r.indiRow.fields()...)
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

// birthLinkRule is the rule ancestors says in its help for a parent family the
// person is not a birth child of: gedcom-go's IsBirthPedigree.
const birthLinkRule = `Only birth links are followed: a parent family counts when the child's FAMC
to it has PEDI BIRTH (in any case) or no PEDI. A parent reached only through
an ADOPTED, FOSTER, SEALING, OTHER or other link, such as a step-parent, is
left out, and so are that parent's ancestors. A parent reached through both a
birth and a non-birth link is kept. --all-links follows every parent family,
whatever its PEDI.`

func newAncestorsCmd() *cobra.Command {
	var cmd *cobra.Command
	cmd = newWalkCmd("ancestors", "parents", "grandparents",
		"the husband before the wife, and several parent families in file order.\n\n"+birthLinkRule,
		func(doc *gedcom.Document, xref string, maxGenerations int) []gedcom.Relative {
			if all, _ := cmd.Flags().GetBool("all-links"); all {
				return doc.AncestorsWithGenerations(xref, maxGenerations)
			}
			return doc.BirthAncestorsWithGenerations(xref, maxGenerations)
		})
	cmd.Example += "\n  gedcom ancestors --all-links family.ged @I1@"
	cmd.Flags().Bool("all-links", false, "follow adoptive, foster, step and other non-birth parent links too")
	return cmd
}

// newWalkCmd builds ancestors or descendants: the two differ only in the
// words of their help and the library walk they call. rules is the help's
// paragraph on the order of rows and any rule of the walk's own.
func newWalkCmd(name, first, second, rules string, walk walkFunc) *cobra.Command {
	cmd := &cobra.Command{
		Use:   name + " <file> <xref>",
		Short: fmt.Sprintf("List a person's %s by generation: %s, %s and on", name, first, second),
		Long: fmt.Sprintf(`List a person's %[1]s, one per line, by generation: 1 is %[2]s,
2 is %[3]s, and so on. The person given is not listed. The xref may be
given without its @ delimiters.

Text output is tab-separated with no header. The fields, which are also the
JSON keys, are generation, xref, name, birth, death and living: the fields of
'gedcom list indi' with the generation first.

Rows are ordered by generation, then in gedcom-go's order within it:
%[4]s

A person reached by more than one path (pedigree collapse, such as a cousin
marriage) is listed once, at the generation of the shortest path.

%[5]s`, name, first, second, rules, linkRule),
		Example: fmt.Sprintf(`  gedcom %[1]s family.ged @I1@
  gedcom %[1]s --generations 3 family.ged I1
  gedcom %[1]s --format json family.ged @I1@ | jq '.[] | select(.generation == 2)'`, name),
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
			doc, living, err := openDocument(cmd, args[0])
			if err != nil {
				return err
			}
			found, err := findRecords(doc, args[1:])
			if err != nil {
				return err
			}
			xref := found[0].XRef
			if doc.GetIndividual(xref) == nil {
				return fmt.Errorf("%s is not an individual", xref)
			}
			rows := relativeRows(doc, living, walk(doc, xref, generations))
			if format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), rows)
			}
			return writeRowsText(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().Int("generations", 0, "list generations 1 to N only; 0 means all")
	return cmd
}

// relativeRows maps a walk to rows in the walk's order. The result is never
// nil, so that no relatives is [] in JSON. gedcom-go skips xrefs that are not
// individuals, but only an unexported comment promises it, so a relative that
// does not resolve is skipped here too rather than dereferenced. living is the
// set of individuals presumed living.
func relativeRows(doc *gedcom.Document, living map[*gedcom.Individual]bool, relatives []gedcom.Relative) []row {
	rows := make([]row, 0, len(relatives))
	for _, r := range relatives {
		i := doc.GetIndividual(r.XRef)
		if i == nil {
			continue
		}
		rows = append(rows, relativeRow{Generation: r.Generation, indiRow: indiRowOf(i, living[i])})
	}
	return rows
}
