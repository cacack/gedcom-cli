package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// removeReport is what remove took out: the lines at the path, the lines
// under them, and the findings the edit would have added, which stopped the
// write.
type removeReport struct {
	Input   string `json:"input"`
	Output  string `json:"output"`
	Written bool   `json:"written"`
	Path    string `json:"path"`
	// Records is the xrefs --records or --records-from named; empty when
	// every record of the path's type was searched.
	Records []string `json:"records"`
	// Removed is the number of lines at Path removed; Substructures is the
	// number of lines under them that went with them.
	Removed        int            `json:"removed"`
	Substructures  int            `json:"substructures"`
	RecordsChanged int            `json:"recordsChanged"`
	Counts         severityCounts `json:"counts"`
	Findings       []finding      `json:"findings"`
}

func newRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "remove <file> <path> -o <out>",
		Short: "Remove every line at one tag path, with the lines under it, writing a new file",
		Long: `Remove every line at a tag path, with every line under it, and write the
result to --output. The input file is never changed. It is the bulk edit for
bookkeeping a record no longer needs, such as an importer's _OID and upload
metadata on a media record once its file is matched.

<path> is a tag path as 'gedcom list <file> tags' prints it: a record type
and the tags down to the line, joined by dots, such as OBJE._OID. Only lines
at exactly that path are removed: OBJE._OID does not match an _OID under an
INDI, nor one under the media record's FILE (OBJE.FILE._OID). The path names
lines below the record level; a record, the header and continuation lines
(CONC, CONT) cannot be removed this way ('gedcom delete' removes records).

--records limits the edit to the records named, comma-separated or repeated;
--records-from reads them from a file, one xref per line, skipping blank lines
and lines starting with #; a file that lists none is an error. An xref may be
given without its @ delimiters. An xref the file does not define, or that
names a record of another type than the path's, is an error and nothing is
written.

Before writing, the output is validated by gedcom-go, with its grammar check,
against the file's GEDCOM version. The command decides nothing: a removal
that adds a finding the input did not have, such as a media record left with
no FILE, writes nothing and exits 1, with those findings reported. A path
that matches no line is not an error: the report says 0 removed and the file
is written byte-identical. Every other line is written exactly as it was
read.

The report gives the lines removed, the lines under them removed with them,
and the records changed. With --redact-living, a finding about a
presumed-living person reads Living; the file written is not redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.`,
		Example: `  gedcom list --vendor family.ged tags
  gedcom remove family.ged OBJE._OID -o out.ged
  gedcom remove family.ged OBJE._OID --records @O1@,@O2@ -o out.ged
  gedcom remove --format json family.ged OBJE._UPD --records-from matched.txt -o out.ged | jq .removed`,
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
			xrefs, err := readRemoveRecords(cmd)
			if err != nil {
				return err
			}

			report, editErr := remove(args[0], path, xrefs, opts, func(doc *gedcom.Document) error {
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
				err = writeRemoveText(w, report)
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

// readRemoveRecords reads --records or --records-from: nil when neither is
// given, which names every record.
func readRemoveRecords(cmd *cobra.Command) ([]string, error) {
	flags := cmd.Flags()
	xrefs, err := flags.GetStringSlice("records")
	if err != nil {
		return nil, err
	}
	from, err := flags.GetString("records-from")
	if err != nil {
		return nil, err
	}
	switch {
	case flags.Changed("records") && flags.Changed("records-from"):
		return nil, usageError{fmt.Errorf("give --records or --records-from, not both")}
	case flags.Changed("records"):
		if len(xrefs) == 0 || slices.Contains(xrefs, "") {
			return nil, usageError{fmt.Errorf("--records holds an empty xref")}
		}
		return xrefs, nil
	case from == "" && flags.Changed("records-from"):
		return nil, usageError{fmt.Errorf("--records-from needs a file")}
	case from != "":
		rows, err := readBatch(from, 1, 1, "one xref")
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, usageError{fmt.Errorf("%s lists no xrefs", from)}
		}
		xrefs = []string{}
		for _, row := range rows {
			xrefs = append(xrefs, row.fields[0])
		}
		return xrefs, nil
	}
	return nil, nil
}

// remove takes each line at path, with the lines under it, out of the
// records of path's type in the file at in, or of the records xrefs names
// when it is not nil, and, when validation finds nothing new, writes the
// result with write. It returns the report once the file is read and the
// records resolved, with an error when the write was stopped.
func remove(in string, path, xrefs []string, opts livingOptions, write func(*gedcom.Document) error) (*removeReport, error) {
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
	report := &removeReport{
		Path:     strings.Join(path, "."),
		Records:  named,
		Findings: []finding{},
	}

	tag := path[len(path)-1]
	done := map[*gedcom.Record]bool{}
	for _, record := range records {
		if string(record.Type) != path[0] || done[record] {
			continue
		}
		done[record] = true
		// The lines at path are the children tagged tag of the lines at the
		// path above it, or of the record itself.
		parents := []*gedcom.Tag{nil}
		if len(path) > 2 {
			parents = record.FindAll(path[1 : len(path)-1]...)
		}
		lines, removed := len(record.Tags), 0
		for _, parent := range parents {
			removed += record.RemoveChildren(parent, tag)
		}
		report.Removed += removed
		report.Substructures += lines - len(record.Tags) - removed
		if removed > 0 {
			report.RecordsChanged++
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

// writeRemoveText writes a summary line, then the findings the edit adds,
// which stopped the write.
func writeRemoveText(w io.Writer, r *removeReport) error {
	var b strings.Builder
	if r.Written {
		fmt.Fprintf(&b, "wrote %s: ", outputName(r.Output))
	} else {
		fmt.Fprintf(&b, "%s not written: ", outputName(r.Output))
	}
	fmt.Fprintf(&b, "%s %s removed, %s under them, %s changed\n", plural(r.Removed, "line", "lines"), r.Path,
		plural(r.Substructures, "line", "lines"), plural(r.RecordsChanged, "record", "records"))
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		return nil
	}
	return writeFindingGroups(w, r.Counts, r.Findings)
}
