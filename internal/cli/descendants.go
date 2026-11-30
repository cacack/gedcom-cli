package cli

import (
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

func newDescendantsCmd() *cobra.Command {
	return newWalkCmd("descendants", "children", "grandchildren", "child",
		"children in the file order of their families, then of the CHIL lines.\n\n"+birthChildRule,
		(*gedcom.Document).BirthDescendantsWithGenerations,
		(*gedcom.Document).DescendantsWithGenerations)
}
