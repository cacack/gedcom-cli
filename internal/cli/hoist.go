package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// hoistReport is what hoist moved up to the record, what it dropped as a
// repeat of a structure already there, and the findings the edit would have
// added, which stopped the write.
type hoistReport struct {
	Input   string `json:"input"`
	Output  string `json:"output"`
	Written bool   `json:"written"`
	Path    string `json:"path"`
	// Records is the xrefs --records or --records-from named; empty when
	// every record of the path's type was searched.
	Records []string `json:"records"`
	// Moved is the number of lines at Path moved to their record; Dropped
	// is the number removed instead, as equal to one already there.
	Moved   int            `json:"moved"`
	Dropped int            `json:"dropped"`
	Changed []hoistChange  `json:"changed"`
	Counts  severityCounts `json:"counts"`
	// Findings is the findings the edit adds, which stopped the write.
	Findings []finding `json:"findings"`
}

// hoistChange is one record's lines moved and dropped.
type hoistChange struct {
	XRef    string `json:"xref"`
	Moved   int    `json:"moved"`
	Dropped int    `json:"dropped"`
}

func newHoistCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hoist <file> <path> -o <out>",
		Short: "Move every line at one tag path up to its record, with the lines under it, writing a new file",
		Long: `Move every line at a tag path, with every line under it, up to the record
it is in, and write the result to --output. The input file is never changed.
It is the bulk edit for a structure written under a line that takes none,
such as a citation of a person's sex, which GEDCOM 7.0 does not permit under
SEX: INDI.SEX.SOUR becomes INDI.SOUR.

<path> is a tag path as 'gedcom list <file> tags' prints it: a record type
and the tags down to the line, joined by dots, such as INDI.SEX.SOUR, at
least two tags below the record. Only lines at exactly that path are moved.
Each keeps its tag and value; its level becomes 1, and the lines under it
move with it, each up by as many levels. A deeper path still goes to the
record, not to the line's parent: INDI.BIRT.SOUR.PAGE puts PAGE at level 1
of the INDI. A moved line goes after the record's last line. A continuation line (CONC, CONT) cannot be moved this way.

A moved structure equal to one already at the record, with the same tag,
value and lines under it, line for line, is dropped rather than repeated, as
gedcom-go's Record.MoveToParent compares them. The report counts it.

--records and --records-from limit the edit to the records named, as for
'gedcom remove'. An xref the file does not define, or that names a record of
another type than the path's, is an error and nothing is written.

Before writing, the output is validated by gedcom-go, with its grammar check,
against the file's GEDCOM version. The command decides nothing: a move that
adds a finding the input did not have, such as a DATE moved to an INDI,
writes nothing and exits 1, with those findings reported. A path that
matches no line is not an error: the report says 0 moved and the file is
written byte-identical. Every line not moved is written exactly as it was
read.

The report gives the lines moved and dropped, in all and per record changed.
With --redact-living, a finding about a presumed-living person reads Living;
the file written is not redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.`,
		Example: `  gedcom validate family.ged
  gedcom hoist family.ged INDI.SEX.SOUR -o out.ged
  gedcom hoist family.ged INDI.SEX.SOUR --records @I1@,@I2@ -o out.ged
  gedcom hoist --format json family.ged INDI.SEX.SOUR -o out.ged | jq .changed`,
		Args: exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			opts, err := readLivingOptions(cmd)
			if err != nil {
				return err
			}
			out, err := outputPath(cmd, args[0])
			if err != nil {
				return err
			}
			path, err := retagPath(args[1])
			if err != nil {
				return err
			}
			if len(path) < 3 {
				return usageError{fmt.Errorf("invalid path %q: a line at it is at its record already; want two tags or more below the record, such as INDI.SEX.SOUR", args[1])}
			}
			xrefs, err := readRemoveRecords(cmd)
			if err != nil {
				return err
			}

			report, editErr := hoist(args[0], path, xrefs, opts, func(doc *gedcom.Document) error {
				return writeOutput(cmd, out, doc)
			})
			if report == nil {
				return editErr
			}
			report.Input, report.Output = args[0], out
			if editErr != nil {
				editErr = fmt.Errorf("%w; %s not written", editErr, outputName(out))
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				err = writeJSON(w, report)
			} else {
				err = writeHoistText(w, report)
			}
			if err != nil {
				return err
			}
			return editErr
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().StringSlice("records", nil, "only the records with these xrefs; comma-separated or repeated")
	cmd.Flags().String("records-from", "", "only the records whose xrefs this file lists, one per line")
	return cmd
}

// hoist moves each line at path, with the lines under it, up to its record
// in the records of path's type in the file at in, or in the records xrefs
// names when it is not nil, and, when validation finds nothing new, writes
// the result with write. It returns the report once the file is read and the
// records resolved, with an error when the write was stopped.
func hoist(in string, path, xrefs []string, opts livingOptions, write func(*gedcom.Document) error) (*hoistReport, error) {
	res, err := decodeForWrite(in)
	if err != nil {
		return nil, err
	}
	doc := res.Document
	records := doc.Records
	named := []string{}
	if xrefs != nil {
		if records, err = findRecords(doc, xrefs); err != nil {
			return nil, err
		}
		for _, record := range records {
			if string(record.Type) != path[0] {
				return nil, fmt.Errorf("%s is a record of type %s, not %s", record.XRef, record.Type, path[0])
			}
			named = append(named, record.XRef)
		}
	}
	hidden := hiddenRecords(doc, presumedLiving(doc, opts.cfg))
	before := validationKeys(doc)
	report := &hoistReport{
		Path:     strings.Join(path, "."),
		Records:  named,
		Changed:  []hoistChange{},
		Findings: []finding{},
	}

	var version gedcom.Version
	if doc.Header != nil {
		version = doc.Header.Version
	}
	done := map[*gedcom.Record]bool{}
	for _, record := range records {
		if string(record.Type) != path[0] || done[record] {
			continue
		}
		done[record] = true
		change := hoistChange{XRef: record.XRef}
		for _, line := range record.FindAll(path[1:]...) {
			moved, dropped := record.MoveToParent(line, nil, version)
			if moved {
				change.Moved++
			}
			if dropped {
				change.Dropped++
			}
		}
		if change.Moved+change.Dropped > 0 {
			report.Moved += change.Moved
			report.Dropped += change.Dropped
			report.Changed = append(report.Changed, change)
		}
	}

	decoder.SyncEntities(doc)
	report.Findings = addedFindings(doc, before)
	if opts.redact {
		redactFindings(report.Findings, doc, hidden)
	}
	report.Counts = countSeverities(report.Findings)
	if len(report.Findings) > 0 {
		return report, found(fmt.Errorf("the edit adds %s", plural(len(report.Findings), "finding", "findings")))
	}
	if err := write(doc); err != nil {
		return nil, err
	}
	report.Written = true
	return report, nil
}

// writeHoistText writes a summary line, a line for each record changed, then
// the findings the edit adds, which stopped the write.
func writeHoistText(w io.Writer, r *hoistReport) error {
	var b strings.Builder
	if r.Written {
		fmt.Fprintf(&b, "wrote %s: ", outputName(r.Output))
	} else {
		fmt.Fprintf(&b, "%s not written: ", outputName(r.Output))
	}
	fmt.Fprintf(&b, "%s %s moved to the record, %d dropped as repeats, %s changed\n", plural(r.Moved, "line", "lines"), r.Path,
		r.Dropped, plural(len(r.Changed), "record", "records"))
	for _, c := range r.Changed {
		fmt.Fprintf(&b, "  %s\t%d moved\t%d dropped\n", c.XRef, c.Moved, c.Dropped)
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		return nil
	}
	return writeFindingGroups(w, r.Counts, r.Findings)
}
