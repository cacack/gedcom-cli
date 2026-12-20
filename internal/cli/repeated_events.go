package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/cacack/gedcom-go/v3/merge"
	"github.com/spf13/cobra"
)

// repeatedGroup is the substructures of one record that record the same
// event.
type repeatedGroup struct {
	XRef    string           `json:"xref"`
	Tag     string           `json:"tag"`
	Members []repeatedMember `json:"members"`
}

// repeatedMember is one substructure of a group: its position among the
// record's lines with its tag, as fold-event's --keep and --drop take it, and
// its lines.
type repeatedMember struct {
	Position int      `json:"position"`
	Lines    []string `json:"lines"`
}

// repeatedFold is one substructure folded into the first of its group.
type repeatedFold struct {
	XRef string `json:"xref"`
	mergedFold
}

// repeatedFoldReport is what --fold did.
type repeatedFoldReport struct {
	writeReport
	Folded []repeatedFold `json:"folded"`
}

// repeatedReport is what repeated-events and repeated-names print without
// --fold.
type repeatedReport struct {
	Groups []repeatedGroup `json:"groups"`
}

// repeatedCommand is what repeated-events and repeated-names differ in: the
// help, the record types searched, and the library calls that find and fold
// the groups.
type repeatedCommand struct {
	use, short, long, example string
	// types are the record types an <xref> may name, and want says so in an
	// error.
	types []gedcom.RecordType
	want  string
	find  func(doc *gedcom.Document, xrefs ...string) []repeatedFound
	fold  func(doc *gedcom.Document, xrefs ...string) (*gedcom.Document, *merge.FoldReport, error)
}

// repeatedFound is one group the library found: a merge.EventGroup or a
// merge.NameGroup.
type repeatedFound struct {
	XRef    string
	Members []merge.Substructure
}

func newRepeatedEventsCmd() *cobra.Command {
	return newRepeatedCmd(repeatedCommand{
		use:   "repeated-events <file> [<xref|->...] [--fold -o <out>]",
		short: "Report events a record holds twice, and fold them into one, writing a new file",
		long: `Report the substructures of one individual or family record that record the
same event: a birth written twice, say, as a merge made without --fold-events
or an import can leave it. Every individual and family is searched, or only
the records <xref> names.

The rule is the one merge people --fold-events folds by:

` + sameEventHelp + `

` + repeatedReportHelp("the substructures of one record that record the\nsame event", "a citation, a note, a place") + `

A substructure's lines are joined with " | ". With --redact-living, those of
a presumed-living person, and of a family with one as a spouse, read Living;
the file written is not redacted.

` + repeatedOutputHelp + `

See also: ` + foldEventsHelp,
		example: `  gedcom repeated-events family.ged
  gedcom repeated-events family.ged @I1@ @F2@
  gedcom repeated-events --fold family.ged -o folded.ged
  gedcom repeated-events --format json family.ged | jq '.groups[] | select(.tag == "BIRT")'`,
		types: []gedcom.RecordType{gedcom.RecordTypeIndividual, gedcom.RecordTypeFamily},
		want:  "an individual or a family",
		find: func(doc *gedcom.Document, xrefs ...string) []repeatedFound {
			var found []repeatedFound
			for _, g := range merge.RepeatedEvents(doc, xrefs...) {
				found = append(found, repeatedFound{XRef: g.XRef, Members: g.Members})
			}
			return found
		},
		fold: merge.FoldRepeatedEvents,
	})
}

// repeatedReportHelp is the help on the report and on --fold that
// repeated-events and repeated-names share; group is what one group is, as
// the report lists it, one "\n" per wrapped line, and lacks the lines a first
// member may gain.
func repeatedReportHelp(group, lacks string) string {
	const indent = "                          " // the column of "xref" above
	group = strings.ReplaceAll(group, "\n", "\n"+indent)
	return `The report lists one group per line, tab-separated:

  repeated  xref, tag, lines...
` + indent + group + `, in file order, each as its lines

--format json lists the groups under "groups", each with xref, tag and
members, each member with its position and lines. The position is the
member's place among the record's lines with its tag, from 1 in file order:
what 'gedcom fold-event' --keep and --drop take, to fold one member into
another by hand.

With --fold, each group is folded into its first member: the first member's
lines stay, and each line of the others it lacks is added (` + lacks + `),
so a line both hold identically is kept once; the others are removed. The
result is written to --output; the input file is never changed, and every
record with nothing to fold is written exactly as read. Folding the output
again folds nothing. The report then lists, instead:

  folded    xref, tag, lines, into
                          a substructure removed, folded into the first of
                          its group; into is that one once every fold into
                          it is done

and --format json lists them under "folded", each with xref, tag, lines and
into.`
}

// repeatedOutputHelp is the help on -o that repeated-events and
// repeated-names share.
const repeatedOutputHelp = `-o is required with --fold, and only then, and may not name file. An
existing output file is replaced only once the whole result is written. With
-o - the GEDCOM goes to stdout and the report to stderr.`

// newRepeatedCmd builds repeated-events or repeated-names from c.
func newRepeatedCmd(c repeatedCommand) *cobra.Command {
	cmd := &cobra.Command{
		Use:     c.use,
		Short:   c.short,
		Long:    c.long,
		Example: c.example,
		Args:    minArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			opts, err := readLivingOptions(cmd)
			if err != nil {
				return err
			}
			fold, err := cmd.Flags().GetBool("fold")
			if err != nil {
				return err
			}
			out := ""
			if fold {
				if out, err = outputPath(cmd, args[0]); err != nil {
					return err
				}
			} else if cmd.Flags().Changed("output") {
				return usageError{errors.New("--output (-o) writes the folded file: add --fold")}
			}

			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			doc := res.Document
			given, err := recordArgs(cmd, args[1:])
			if err != nil {
				return err
			}
			xrefs, err := repeatedTargets(doc, given, c.types, c.want)
			if err != nil {
				return err
			}
			hidden := map[string]bool{}
			if opts.redact {
				for record := range hiddenRecords(doc, presumedLiving(doc, opts.cfg)) {
					hidden[record.XRef] = true
				}
			}

			if !fold {
				groups := newRepeatedGroups(doc, c.find(doc, xrefs...), hidden)
				if format == formatJSON {
					return writeJSON(cmd.OutOrStdout(), repeatedReport{Groups: groups})
				}
				return writeRepeatedText(cmd.OutOrStdout(), groups)
			}

			folded, libReport, err := c.fold(doc, xrefs...)
			if err != nil {
				return err
			}
			if err := writeOutput(cmd, out, folded); err != nil {
				return err
			}
			report := &repeatedFoldReport{writeReport: newWriteReport(args[0], out), Folded: make([]repeatedFold, 0, len(libReport.Folded))}
			report.Written = true
			for _, f := range libReport.Folded {
				report.Folded = append(report.Folded, repeatedFold{XRef: f.XRef, mergedFold: mergedFold{
					Tag:   f.Drop.Tags[0].Tag,
					Lines: newMergedPart(f.Drop, hidden[f.XRef]).Lines,
					Into:  newMergedPart(f.Into, hidden[f.XRef]).Lines,
				}})
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				return writeJSON(w, report)
			}
			for _, f := range report.Folded {
				if _, err := fmt.Fprintln(w, "folded\t"+f.XRef+"\t"+f.Tag+"\t"+strings.Join(f.Lines, " | ")+"\t"+strings.Join(f.Into, " | ")); err != nil {
					return err
				}
			}
			return nil
		},
	}
	addOutputFlag(cmd)
	// -o is required only with --fold (repeatedOutputHelp).
	cmd.Flags().Lookup("output").Usage = `file to write the folded result to, or "-" for stdout (required with --fold)`
	cmd.Flags().Bool("fold", false, "fold each group into its first member, writing the result to --output")
	return cmd
}

// repeatedTargets is the xrefs of the records args names, each of one of
// types (want says which); none when args is empty, which searches every
// record.
func repeatedTargets(doc *gedcom.Document, args []string, types []gedcom.RecordType, want string) ([]string, error) {
	records, err := findRecords(doc, args)
	if err != nil {
		return nil, err
	}
	xrefs := make([]string, 0, len(records))
	for _, record := range records {
		if !slices.Contains(types, record.Type) {
			return nil, fmt.Errorf("%s is a %s record; want %s", record.XRef, record.Type, want)
		}
		xrefs = append(xrefs, record.XRef)
	}
	return xrefs, nil
}

// newRepeatedGroups is the library's groups in doc as the report prints
// them, with the lines of the records hidden names redacted.
func newRepeatedGroups(doc *gedcom.Document, groups []repeatedFound, hidden map[string]bool) []repeatedGroup {
	out := make([]repeatedGroup, 0, len(groups))
	for _, g := range groups {
		record := doc.GetRecord(g.XRef)
		group := repeatedGroup{XRef: g.XRef, Tag: g.Members[0].Tags[0].Tag}
		for _, m := range g.Members {
			group.Members = append(group.Members, repeatedMember{
				Position: linePosition(record, m.Tags[0]),
				Lines:    newMergedPart(m, hidden[g.XRef]).Lines,
			})
		}
		out = append(out, group)
	}
	return out
}

// writeRepeatedText writes one line per group.
func writeRepeatedText(w io.Writer, groups []repeatedGroup) error {
	for _, g := range groups {
		fields := []string{"repeated", g.XRef, g.Tag}
		for _, m := range g.Members {
			fields = append(fields, strings.Join(m.Lines, " | "))
		}
		if _, err := fmt.Fprintln(w, strings.Join(fields, "\t")); err != nil {
			return err
		}
	}
	return nil
}
