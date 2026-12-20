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

// The reasons a PUBL's DATE or PLAC is refused.
const (
	foldPublRepeated      = "repeated"
	foldPublSubstructures = "substructures"
)

// foldPublReport is what fold-publ did, or why it wrote nothing.
type foldPublReport struct {
	Input   string `json:"input"`
	Output  string `json:"output"`
	Written bool   `json:"written"`
	// Records is the xrefs --records or --records-from named; empty when
	// every source record was searched.
	Records []string `json:"records"`
	// Folded are the PUBL lines changed, in file order; when Written is
	// false, those that would have been, less any with a line refused.
	Folded []foldPublChange `json:"folded"`
	// Refused is each DATE or PLAC that cannot be folded, which stopped the
	// write.
	Refused  []foldPublRefusal `json:"refused"`
	Counts   severityCounts    `json:"counts"`
	Findings []finding         `json:"findings"`
}

// foldPublChange is one source's PUBL, before and after its DATE and PLAC
// are folded into it.
type foldPublChange struct {
	XRef string `json:"xref"`
	// Line is the PUBL's input line.
	Line   int    `json:"line,omitempty"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// foldPublRefusal is a DATE or PLAC under a PUBL that cannot be folded.
type foldPublRefusal struct {
	XRef string `json:"xref"`
	// Line is the DATE or PLAC's input line, and Tag its tag.
	Line int    `json:"line,omitempty"`
	Tag  string `json:"tag"`
	// Reason is "repeated" (the PUBL has a second line with Tag) or
	// "substructures" (the line has lines under it, the first named by
	// Target).
	Reason string `json:"reason"`
	Target string `json:"target,omitempty"`
}

// foldPublEdit is one PUBL to change, with the DATE and PLAC that go.
type foldPublEdit struct {
	record      *gedcom.Record
	publ        *gedcom.Tag
	date, place *gedcom.Tag
	change      foldPublChange
}

func newFoldPublCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fold-publ <file> [--records <xrefs> | --records-from <file>] -o <out>",
		Short: "Fold a source's PUBL DATE and PLAC into the PUBL text, writing a new file",
		Long: `Fold the DATE and PLAC lines under each source record's PUBL into the
PUBL's value, and write the result to --output. The input file is never
changed. PUBL is text alone in GEDCOM 5.5.1 and 7.0, but some vendor
exports write the publication's date and place under it, which 'gedcom
validate' reports as not permitted there; nothing else in the record can
hold them without losing what they say.

The PUBL value is rewritten in citation order, place, publisher, date:

  <place>: <publisher>, <date>

With only a PLAC it is "<place>: <publisher>", with only a DATE
"<publisher>, <date>". An empty part is left out, so a PUBL with no value
of its own becomes "<place>, <date>". Each value is taken whole, its CONC
and CONT lines folded in, and the PUBL is written back split as the file's
GEDCOM version requires. The DATE and PLAC lines are removed. A PUBL with
neither, and a source with no PUBL, is unchanged.

--records limits the edit to the source records named, comma-separated or
repeated; --records-from reads them from a file, one xref per line, skipping
blank lines and lines starting with #; a file that lists none is an error. An
xref may be given without its @ delimiters. An xref the file does not define,
or that names a record other than a source, is an error and nothing is
written.

A DATE or PLAC refused, with its record and input line, stops the write with
exit code 1:

  repeated       the PUBL has two DATE lines, or two PLAC lines: which one
                 comes first is the researcher's to say
  substructures  the line has lines under it other than its CONC and CONT,
                 such as a MAP: nothing says what becomes of them, and
                 nothing is dropped silently

Before writing, the output is validated by gedcom-go, with its grammar check,
against the file's GEDCOM version. An edit that adds a finding the input did
not have writes nothing and exits 1, with those findings reported. Every
line but the PUBL lines changed, their continuation lines and the DATE and
PLAC removed is written exactly as it was read, so a file with no PUBL to
fold is written byte-identical.

The report starts with a summary line, then lists, tab-separated:

  folded    xref, before, after
                          a PUBL changed, its value as read and as written
  refused   xref, line, tag, reason
                          a DATE or PLAC that stopped the write

Source records are never redacted; with --redact-living, a finding about a
presumed-living person reads Living. The file written is not redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.`,
		Example: `  gedcom validate family.ged
  gedcom fold-publ family.ged -o out.ged
  gedcom fold-publ family.ged --records @S1@,@S2@ -o out.ged
  gedcom fold-publ --format json family.ged -o out.ged | jq .folded`,
		Args: exactArgs(1),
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
			xrefs, err := readRemoveRecords(cmd)
			if err != nil {
				return err
			}

			report, editErr := foldPubl(args[0], xrefs, opts, func(doc *gedcom.Document) error {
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
				err = writeFoldPublText(w, report)
			}
			if err != nil {
				return err
			}
			return editErr
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().StringSlice("records", nil, "only the source records with these xrefs; comma-separated or repeated")
	cmd.Flags().String("records-from", "", "only the source records whose xrefs this file lists, one per line")
	return cmd
}

// foldPubl folds the DATE and PLAC under each PUBL of the source records in
// the file at in, or of the records xrefs names when it is not nil, into the
// PUBL's value and, when none is refused and validation finds nothing new,
// writes the result with write. It returns the report once the file is read
// and the records resolved, with an error when the write was stopped.
func foldPubl(in string, xrefs []string, opts livingOptions, write func(*gedcom.Document) error) (*foldPublReport, error) {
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
			if record.Type != gedcom.RecordTypeSource {
				return nil, fmt.Errorf("%s is a record of type %s, not SOUR", record.XRef, record.Type)
			}
			named = append(named, record.XRef)
		}
	}
	before := validationKeys(doc)
	report := &foldPublReport{Records: named, Folded: []foldPublChange{}, Refused: []foldPublRefusal{}, Findings: []finding{}}

	var edits []foldPublEdit
	done := map[*gedcom.Record]bool{}
	for _, record := range records {
		if record.Type != gedcom.RecordTypeSource || done[record] {
			continue
		}
		done[record] = true
		for _, publ := range record.FindAll("PUBL") {
			edit, refused := planFoldPubl(record, publ)
			report.Refused = append(report.Refused, refused...)
			if edit != nil {
				edits = append(edits, *edit)
				report.Folded = append(report.Folded, edit.change)
			}
		}
	}
	if len(report.Refused) > 0 {
		return report, found(fmt.Errorf("%s refused", plural(len(report.Refused), "line is", "lines are")))
	}

	var version gedcom.Version
	if doc.Header != nil {
		version = doc.Header.Version
	}
	for _, e := range edits {
		for _, line := range []*gedcom.Tag{e.date, e.place} {
			if line == nil {
				continue
			}
			if i := slices.Index(e.record.Tags, line); i >= 0 {
				e.record.Tags = slices.Delete(e.record.Tags, i, i+len(e.record.Subtree(line)))
			}
		}
		e.record.SetFullValue(e.publ, e.change.After, version)
	}

	decoder.SyncEntities(doc)
	report.Findings = addedFindings(doc, before)
	if opts.redact {
		redactFindings(report.Findings, doc, hiddenRecords(doc, presumedLiving(doc, opts.cfg)))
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

// planFoldPubl is the edit that folds publ's DATE and PLAC into its value,
// and each of those lines that cannot be folded. The edit is nil when publ
// has neither, or when one is refused.
func planFoldPubl(record *gedcom.Record, publ *gedcom.Tag) (*foldPublEdit, []foldPublRefusal) {
	edit := &foldPublEdit{record: record, publ: publ}
	var refused []foldPublRefusal
	for _, tag := range record.Subtree(publ)[1:] {
		if tag == nil || tag.Level != publ.Level+1 || (tag.Tag != "DATE" && tag.Tag != "PLAC") {
			continue
		}
		refuse := func(reason, target string) {
			refused = append(refused, foldPublRefusal{XRef: record.XRef, Line: tag.LineNumber, Tag: tag.Tag, Reason: reason, Target: target})
		}
		slot := &edit.date
		if tag.Tag == "PLAC" {
			slot = &edit.place
		}
		if *slot != nil {
			refuse(foldPublRepeated, "")
			continue
		}
		*slot = tag
		if sub := firstSubstructure(record, tag); sub != nil {
			refuse(foldPublSubstructures, sub.Tag)
		}
	}
	if len(refused) > 0 || (edit.date == nil && edit.place == nil) {
		return nil, refused
	}
	value := record.FullValue(publ)
	edit.change = foldPublChange{
		XRef:   record.XRef,
		Line:   publ.LineNumber,
		Before: value,
		After:  publText(record.FullValue(edit.place), value, record.FullValue(edit.date)),
	}
	return edit, refused
}

// publText is a publication's place, publisher and date in citation order,
// "<place>: <publisher>, <date>", leaving out an empty part.
func publText(place, publisher, date string) string {
	text := publisher
	if place != "" {
		if text == "" {
			text = place
		} else {
			text = place + ": " + text
		}
	}
	if date != "" {
		if text == "" {
			text = date
		} else {
			text += ", " + date
		}
	}
	return text
}

// foldPublRefusalText is how the text report names each refusal reason,
// given the refusal's tag and Target.
var foldPublRefusalText = map[string]func(tag, target string) string{
	foldPublRepeated:      func(tag, _ string) string { return "PUBL has two " + tag },
	foldPublSubstructures: func(_, target string) string { return "line has " + target + " under it" },
}

// writeFoldPublText writes a summary line, each PUBL folded, then what
// stopped the write: the refused lines, or the findings the edit adds.
func writeFoldPublText(w io.Writer, r *foldPublReport) error {
	var b strings.Builder
	if r.Written {
		fmt.Fprintf(&b, "wrote %s: ", outputName(r.Output))
	} else {
		fmt.Fprintf(&b, "%s not written: ", outputName(r.Output))
	}
	fmt.Fprintf(&b, "%s folded", plural(len(r.Folded), "PUBL", "PUBL"))
	if len(r.Refused) > 0 {
		fmt.Fprintf(&b, ", %s refused", plural(len(r.Refused), "line", "lines"))
	}
	b.WriteString("\n")
	for _, f := range r.Folded {
		fmt.Fprintf(&b, "  folded\t%s\t%s\t%s\n", f.XRef, oneLine(f.Before), oneLine(f.After))
	}
	for _, f := range r.Refused {
		fmt.Fprintf(&b, "  refused\t%s\tline %d\t%s\t%s\n", f.XRef, f.Line, f.Tag, foldPublRefusalText[f.Reason](f.Tag, f.Target))
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		return nil
	}
	return writeFindingGroups(w, r.Counts, r.Findings)
}
