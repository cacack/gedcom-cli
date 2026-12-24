package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/cacack/gedcom-go/v3/merge"
	"github.com/spf13/cobra"
)

// foldEventProbe is the note prefix fold-event passes gedcom-go when the
// caller gave none, so a conflicting fold still comes back with its report
// and the conflicts can be named line by line. A fold with no conflict
// writes no note, so its result is the one an empty prefix gives; a fold
// with one is refused and its result is not used.
const foldEventProbe = "fold-event probe: "

// foldEventConflict is one line of the dropped event that the kept event
// holds differently where it may hold only one.
type foldEventConflict struct {
	// Lines are the dropped line and those beneath it; Kept are the kept
	// event's, which stay.
	Lines []string `json:"lines"`
	Kept  []string `json:"kept"`
}

// foldEventFold is one event folded into another of its record.
type foldEventFold struct {
	// Row is the --batch line the fold came from; 0 (null in JSON) without
	// --batch.
	Row  optInt `json:"row"`
	XRef string `json:"xref"`
	Tag  string `json:"tag"`
	Keep int    `json:"keep_position"`
	Drop int    `json:"drop_position"`
	// Lines are the dropped event as it was; Into is the kept event as
	// written.
	Lines []string `json:"lines"`
	Into  []string `json:"into"`
	// Noted are the conflicts written under the kept event as a NOTE
	// (--note-prefix); without a prefix a fold with any is refused.
	Noted []foldEventConflict `json:"noted"`
}

// foldEventReport is what fold-event did, or why it wrote nothing.
type foldEventReport struct {
	writeReport
	// Folded are the folds made, in row order; when Written is false, those
	// that would have been.
	Folded []foldEventFold `json:"folded"`
	// Refused are the folds with a conflict and no --note-prefix, each with
	// its conflicts in Noted.
	Refused []foldEventFold `json:"refused"`
	// Findings are the validation findings the folds add, which stop the
	// write.
	Findings []finding      `json:"findings"`
	Counts   severityCounts `json:"counts"`
}

// foldEventRow is one fold the command line asks for: the keep'th and
// drop'th level-1 tag lines of xref, from 1, in file order.
type foldEventRow struct {
	label      string
	line       int // the --batch line; 0 for the command line
	xref, tag  string
	keep, drop int
}

func newFoldEventCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fold-event <file> (<xref> <tag> --keep <n> --drop <m> | --batch <tsv>) [--note-prefix <text>] -o <out>",
		Short: "Fold one named event of a record into another, noting the values that lose, writing a new file",
		Long: `Fold two events or attributes of one individual or family record that you
have decided are one event, whether or not 'gedcom repeated-events' finds
them the same: the drop'th line with <tag> directly under the record is
folded into the keep'th, both counted from 1 in file order, as
repeated-events lists them. Nothing is folded that is not named.

gedcom-go's merge.FoldEvent does the fold:

  - A line the event may hold only once (PLAC, DATE, TYPE, AGE, ADDR, CAUS
    and the rest, by the grammar of the file's GEDCOM version) that the kept
    event lacks is moved under it; one it holds identically is kept once;
    one it holds differently is a conflict, and the kept event's stays.
  - The two events' own values conflict when they differ; an empty value and
    "Y" are the same.
  - Every other line of the dropped event (a citation, a note, a media link,
    a vendor tag) is moved under the kept event with everything beneath it,
    unless the kept event holds one with the same lines.
  - The dropped event is removed.

A conflict is never dropped silently. With --note-prefix, each is written
under the kept event as "NOTE <prefix><TAG> <value>", the dropped line's tag
and value (and, on lines of their own, those beneath it), so
--note-prefix "Also given as " writes "NOTE Also given as PLAC Ohio, USA".
Without --note-prefix, a fold with any conflict stops the write: the report
names the record, the tag and each conflicting line, the exit code is 1 and
nothing is written.

Several folds in one run:

  --batch <tsv>     fold the rows of a tab-separated file, one per line:
                    xref, tag, keep, drop; blank lines and lines starting
                    with # are skipped

Every position, on the command line or in --batch, is counted in the input
file as read, and the folds run in row order, each on the result of the one
before. Every row is checked before anything is folded: a record that is not
an individual or family, a keep or drop the record does not have, keep and
drop the same, or an event an earlier row dropped is reported, by line, the
exit code is 3 and nothing is written. Every row is applied or none is. An
empty --batch folds nothing and writes the file as read. On the command
line, keep and drop the same is a usage error (exit code 2).

Before writing, the output is validated by gedcom-go, with its grammar check,
against the file's GEDCOM version. A fold that adds a finding the input did
not have writes nothing and exits 1, with those findings reported. A record
the edit leaves unreferenced (UNREFERENCED_RECORD) does not stop it. Every
line but the dropped events and the notes written is written exactly as it was
read, and every other record is byte-identical.

The report starts with a summary line, then lists, tab-separated:

  folded    xref, tag, lines, into
                          an event removed, as its lines joined with " | ",
                          and the event it was folded into, as written
  noted     xref, tag, lines, kept
                          a conflict written as a NOTE: the dropped line
                          and the kept event's
  conflict  xref, tag, lines, kept
                          a conflict that stopped the write

With --batch, each of these lines starts with "row" and the row's line
number. --format json lists the folds under "folded" and "refused", each
with row (the --batch line, null without --batch), xref, tag,
keep_position, drop_position, lines, into ([] for a fold refused) and noted,
each conflict's lines and kept. With --redact-living, the lines of a presumed-living person, and of
a family with one as a spouse, read Living; the file written is not
redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.

See also: ` + foldEventsHelp,
		Example: `  gedcom repeated-events family.ged @I1@
  gedcom fold-event family.ged @I1@ BIRT --keep 2 --drop 1 --note-prefix "Also given as " -o out.ged
  gedcom fold-event family.ged --batch folds.tsv --note-prefix "Also given as " -o out.ged
  gedcom fold-event --format json family.ged @F1@ MARR --keep 1 --drop 2 -o out.ged | jq .folded`,
		Args: func(cmd *cobra.Command, args []string) error {
			if batch, _ := cmd.Flags().GetString("batch"); batch != "" {
				if len(args) != 1 {
					return argCountError(cmd, errors.New("--batch takes the folds from its file: give <file> alone, without <xref> or <tag>"))
				}
				return nil
			}
			return exactArgs(3)(cmd, args)
		},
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
			rows, err := foldEventRows(cmd, args)
			if err != nil {
				return err
			}
			prefix, err := cmd.Flags().GetString("note-prefix")
			if err != nil {
				return err
			}

			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			report, foldErr := foldEvents(res.Document, rows, prefix, opts, func(doc *gedcom.Document) error {
				return writeOutput(cmd, out, doc)
			})
			if report == nil {
				return foldErr
			}
			report.Input, report.Output = inputName(args[0]), outputName(out)
			if foldErr != nil {
				if _, ok := foldErr.(usageError); ok {
					return foldErr
				}
				foldErr = fmt.Errorf("%w; %s not written", foldErr, outputName(out))
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				err = writeJSON(w, report)
			} else {
				err = writeFoldEventText(w, report)
			}
			if err != nil {
				return err
			}
			return foldErr
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().Int("keep", 0, "the event to keep: its position among the record's lines with <tag>, from 1")
	cmd.Flags().Int("drop", 0, "the event to fold into --keep and remove: its position among the record's lines with <tag>, from 1")
	cmd.Flags().String("batch", "", "tab-separated file of folds, one per line: xref, tag, keep, drop")
	cmd.Flags().String("note-prefix", "", `write each conflicting line under the kept event as "NOTE <prefix><TAG> <value>"; without it a conflict stops the write`)
	return cmd
}

// foldEventRows is the folds the command line names: one from <xref> <tag>
// --keep --drop, or one per row of --batch.
func foldEventRows(cmd *cobra.Command, args []string) ([]foldEventRow, error) {
	batch, _ := cmd.Flags().GetString("batch")
	if batch == "" {
		if !cmd.Flags().Changed("keep") || !cmd.Flags().Changed("drop") {
			return nil, usageError{errors.New("name the events to fold with --keep and --drop, or give --batch")}
		}
		keep, _ := cmd.Flags().GetInt("keep")
		drop, _ := cmd.Flags().GetInt("drop")
		return []foldEventRow{{xref: args[1], tag: args[2], keep: keep, drop: drop}}, nil
	}
	if cmd.Flags().Changed("keep") || cmd.Flags().Changed("drop") {
		return nil, usageError{errors.New("--batch takes keep and drop from its file: give neither --keep nor --drop")}
	}
	lines, err := readBatch(batch, 4, 4, "xref, tag, keep and drop")
	if err != nil {
		return nil, err
	}
	var rows []foldEventRow
	var errs []string
	for _, line := range lines {
		label := fmt.Sprintf("%s line %d", batch, line.line)
		keep, kerr := strconv.Atoi(line.fields[2])
		drop, derr := strconv.Atoi(line.fields[3])
		if kerr != nil || derr != nil {
			errs = append(errs, label+": keep and drop must be numbers, counted from 1")
			continue
		}
		rows = append(rows, foldEventRow{label: label, line: line.line, xref: line.fields[0], tag: line.fields[1], keep: keep, drop: drop})
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n"))
	}
	return rows, nil
}

// foldEventTarget is a row checked against the input: the record's xref and
// the input line numbers of the events to keep and drop, which gedcom-go's
// folds leave on every line they keep.
type foldEventTarget struct {
	row                foldEventRow
	xref               string
	keepLine, dropLine int
}

// checkFoldEventRows checks every row against doc, as read, and returns each
// one's target. Each failure is labeled by row when there are rows from
// --batch. The error is a usageError when every failure is one: a bad tag,
// or keep and drop the same, on the command line. In --batch, every bad row
// is a malformed table.
func checkFoldEventRows(doc *gedcom.Document, rows []foldEventRow) ([]foldEventTarget, error) {
	targets := make([]foldEventTarget, 0, len(rows))
	droppedBy := map[int]string{} // an input line to the row that dropped it
	var errs []string
	usage := true
	fail := func(row foldEventRow, err error) {
		if _, ok := err.(usageError); !ok || row.line > 0 {
			usage = false
		}
		msg := err.Error()
		if row.label != "" {
			msg = row.label + ": " + msg
		}
		errs = append(errs, msg)
	}
	for _, row := range rows {
		if !tagPattern.MatchString(row.tag) || isContinuation(row.tag) {
			fail(row, usageError{fmt.Errorf("invalid tag %q: want an event or attribute tag such as BIRT or RESI", row.tag)})
			continue
		}
		records, err := findRecords(doc, []string{row.xref})
		if err != nil {
			fail(row, err)
			continue
		}
		record := records[0]
		if record.Type != gedcom.RecordTypeIndividual && record.Type != gedcom.RecordTypeFamily {
			fail(row, fmt.Errorf("%s is a %s record; want an individual or a family", record.XRef, record.Type))
			continue
		}
		lines := levelOneLines(record, row.tag)
		has := plural(len(lines), row.tag+" line", row.tag+" lines")
		switch {
		case row.keep < 1 || row.drop < 1:
			fail(row, usageError{errors.New("keep and drop are positions, counted from 1")})
			continue
		case row.keep > len(lines):
			fail(row, fmt.Errorf("%s has %s; keep %d names none", record.XRef, has, row.keep))
			continue
		case row.drop > len(lines):
			fail(row, fmt.Errorf("%s has %s; drop %d names none", record.XRef, has, row.drop))
			continue
		case row.keep == row.drop:
			fail(row, usageError{fmt.Errorf("keep and drop are both %s %d of %s; name two events", row.tag, row.keep, record.XRef)})
			continue
		}
		keep, drop := lines[row.keep-1], lines[row.drop-1]
		if keep.LineNumber == 0 || drop.LineNumber == 0 {
			fail(row, fmt.Errorf("%s %s has no line number in the input", record.XRef, row.tag))
			continue
		}
		if by, ok := droppedBy[keep.LineNumber]; ok {
			fail(row, fmt.Errorf("%s %d of %s was dropped by %s", row.tag, row.keep, record.XRef, by))
			continue
		}
		if by, ok := droppedBy[drop.LineNumber]; ok {
			fail(row, fmt.Errorf("%s %d of %s was dropped by %s", row.tag, row.drop, record.XRef, by))
			continue
		}
		by := row.label
		if by == "" {
			by = "the command line"
		}
		droppedBy[drop.LineNumber] = by
		targets = append(targets, foldEventTarget{row: row, xref: record.XRef, keepLine: keep.LineNumber, dropLine: drop.LineNumber})
	}
	if len(errs) == 0 {
		return targets, nil
	}
	err := errors.New(strings.Join(errs, "\n"))
	if usage {
		return nil, usageError{err}
	}
	return nil, err
}

// levelOneLines are record's level-1 lines with tag, in file order: what
// fold-event's positions count, from 1.
func levelOneLines(record *gedcom.Record, tag string) []*gedcom.Tag {
	var lines []*gedcom.Tag
	for _, t := range record.Tags {
		if t != nil && t.Level == 1 && t.Tag == tag {
			lines = append(lines, t)
		}
	}
	return lines
}

// linePosition is line's position among record's level-1 lines with its tag,
// from 1, as fold-event's --keep and --drop count them: the same line, or
// the one read from the same input line. It is 0 when record holds no such
// line.
func linePosition(record *gedcom.Record, line *gedcom.Tag) int {
	return slices.IndexFunc(levelOneLines(record, line.Tag), func(t *gedcom.Tag) bool {
		return t == line || (line.LineNumber != 0 && t.LineNumber == line.LineNumber)
	}) + 1
}

// levelOneLine is the level-1 line of the record xref in doc that has the
// input line number line, or nil.
func levelOneLine(doc *gedcom.Document, xref string, line int) *gedcom.Tag {
	record := doc.GetRecord(xref)
	if record == nil {
		return nil
	}
	i := slices.IndexFunc(record.Tags, func(t *gedcom.Tag) bool { return t.Level == 1 && t.LineNumber == line })
	if i < 0 {
		return nil
	}
	return record.Tags[i]
}

// foldEvents folds each row's events in doc and, when no fold was refused
// and validation finds nothing new, writes the result with write. It returns
// the report once the rows are checked, with an error when the write was
// stopped; a usageError, with no report, when a row is wrong.
func foldEvents(doc *gedcom.Document, rows []foldEventRow, prefix string, opts livingOptions, write func(*gedcom.Document) error) (*foldEventReport, error) {
	targets, err := checkFoldEventRows(doc, rows)
	if err != nil {
		return nil, err
	}
	hidden := map[string]bool{}
	if opts.redact {
		for record := range hiddenRecords(doc, presumedLiving(doc, opts.cfg)) {
			hidden[record.XRef] = true
		}
	}
	before := validationKeys(doc)
	report := &foldEventReport{Folded: []foldEventFold{}, Refused: []foldEventFold{}, Findings: []finding{}}

	notePrefix := prefix
	if notePrefix == "" {
		notePrefix = foldEventProbe
	}
	for _, t := range targets {
		keep, drop := levelOneLine(doc, t.xref, t.keepLine), levelOneLine(doc, t.xref, t.dropLine)
		folded, lib, err := merge.FoldEvent(doc, t.xref, keep, drop, merge.FoldEventOptions{NotePrefix: notePrefix})
		if err != nil {
			if t.row.label != "" {
				return nil, fmt.Errorf("%s: %w", t.row.label, err)
			}
			return nil, err
		}
		redact := hidden[t.xref]
		f := lib.Folded[0]
		fold := foldEventFold{
			Row:   optInt(t.row.line),
			XRef:  t.xref,
			Tag:   t.row.tag,
			Keep:  t.row.keep,
			Drop:  t.row.drop,
			Lines: newMergedPart(f.Drop, redact).Lines,
			Into:  newMergedPart(f.Into, redact).Lines,
			Noted: make([]foldEventConflict, 0, len(lib.Conflicts)),
		}
		for _, c := range lib.Conflicts {
			fold.Noted = append(fold.Noted, foldEventConflict{
				Lines: newMergedPart(c.Drop, redact).Lines,
				Kept:  newMergedPart(c.Keep, redact).Lines,
			})
		}
		if prefix == "" && len(lib.Conflicts) > 0 {
			// The probe's result holds notes the caller did not ask for.
			fold.Into = []string{}
			report.Refused = append(report.Refused, fold)
			continue
		}
		report.Folded = append(report.Folded, fold)
		doc = folded
	}
	if len(report.Refused) > 0 {
		n := 0
		for _, f := range report.Refused {
			n += len(f.Noted)
		}
		return report, found(fmt.Errorf("%s and no --note-prefix", plural(n, "conflict", "conflicts")))
	}

	report.Findings = addedFindings(doc, before)
	if opts.redact {
		redactFindings(report.Findings, doc, hiddenRecords(doc, presumedLiving(doc, opts.cfg)))
	}
	report.Counts = countSeverities(report.Findings)
	if len(report.Findings) > 0 {
		return report, found(fmt.Errorf("the folds add %s", plural(len(report.Findings), "finding", "findings")))
	}
	if err := write(doc); err != nil {
		return nil, err
	}
	report.Written = true
	return report, nil
}

// writeFoldEventText writes a summary line, each fold and its noted
// conflicts, and what stopped the write.
func writeFoldEventText(w io.Writer, r *foldEventReport) error {
	var b strings.Builder
	noted := 0
	for _, f := range r.Folded {
		noted += len(f.Noted)
	}
	if r.Written {
		fmt.Fprintf(&b, "wrote %s: ", outputName(r.Output))
	} else {
		fmt.Fprintf(&b, "%s not written: ", outputName(r.Output))
	}
	fmt.Fprintf(&b, "%s folded, %s noted", plural(len(r.Folded), "event", "events"), plural(noted, "conflict", "conflicts"))
	if len(r.Refused) > 0 {
		fmt.Fprintf(&b, ", %s refused", plural(len(r.Refused), "fold", "folds"))
	}
	b.WriteString("\n")
	row := func(f foldEventFold) string {
		if f.Row == 0 {
			return ""
		}
		return "row " + strconv.Itoa(int(f.Row)) + "\t"
	}
	for _, f := range r.Folded {
		b.WriteString(row(f) + "folded\t" + f.XRef + "\t" + f.Tag + "\t" + strings.Join(f.Lines, " | ") + "\t" + strings.Join(f.Into, " | ") + "\n")
		for _, c := range f.Noted {
			b.WriteString(row(f) + "noted\t" + f.XRef + "\t" + f.Tag + "\t" + strings.Join(c.Lines, " | ") + "\t" + strings.Join(c.Kept, " | ") + "\n")
		}
	}
	for _, f := range r.Refused {
		for _, c := range f.Noted {
			b.WriteString(row(f) + "conflict\t" + f.XRef + "\t" + f.Tag + "\t" + strings.Join(c.Lines, " | ") + "\t" + strings.Join(c.Kept, " | ") + "\n")
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		return nil
	}
	return writeFindingGroups(w, r.Counts, r.Findings)
}
