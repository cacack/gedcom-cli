package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// keepLatestChanReport is what keep-latest-chan did.
type keepLatestChanReport struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	// Records is the xrefs --records or --records-from named; empty when
	// every record was searched.
	Records []string `json:"records"`
	// Changed is each record whose repeated CHAN lines were reduced to one,
	// in file order.
	Changed []chanChange `json:"changed"`
	// Skipped is each record with repeated CHAN lines left as read, and why.
	Skipped []chanSkip `json:"skipped"`
}

// chanChange is one record's CHAN kept and those removed.
type chanChange struct {
	XRef    string     `json:"xref"`
	Kept    chanLine   `json:"kept"`
	Removed []chanLine `json:"removed"`
}

// chanLine is one CHAN: its input line, its DATE and TIME as written, and,
// for one removed, the NOTE and SNOTE values under it, which may say what the
// kept one does not.
type chanLine struct {
	Line  int      `json:"line"`
	Date  string   `json:"date"`
	Time  string   `json:"time,omitempty"`
	Notes []string `json:"notes,omitempty"`
}

// chanSkip is a record whose CHAN lines were left as read: one at Line
// cannot be read, or Lines tie for the latest.
type chanSkip struct {
	XRef   string `json:"xref"`
	Reason string `json:"reason"`
	Lines  []int  `json:"lines"`
}

// The reasons a record is skipped.
const (
	chanUnreadable = "unreadable"
	chanTie        = "tie"
)

// chanStamp is a CHAN as read: its line, and its DATE and TIME parsed.
type chanStamp struct {
	tag     *gedcom.Tag
	line    chanLine
	date    *gedcom.Date
	clock   time.Duration
	hasTime bool
}

func newKeepLatestChanCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "keep-latest-chan <file> [--records <xrefs> | --records-from <file>] -o <out>",
		Short: "Keep each record's latest CHAN and remove the repeated ones, writing a new file",
		Long: `Keep the latest of a record's CHAN lines and remove the others, with the
lines under them, and write the result to --output. The input file is never
changed. A record holds at most one CHAN in GEDCOM 5.5.1 and 7.0, and 'gedcom
validate' reports a second as CARDINALITY_EXCEEDED, but files merged or
exported by vendor software can hold several. CHAN says when the record last
changed, so only the latest is true. Every record type is handled.

The latest is decided by DATE, then TIME. A DATE is read by gedcom-go and
must be an exact date, a day, month and year with no keyword. A TIME is
hh:mm, hh:mm:ss or hh:mm:ss.fs, with a trailing Z in 7.0 read as the same
time. A record is left as read, and reported as skipped, when one of its CHAN
lines cannot be read, or when no one CHAN is later than every other:

  unreadable  a CHAN has no DATE, a DATE that is not an exact date, or a
              TIME that is not a time
  tie         two CHAN lines have the same DATE and TIME, or the same DATE
              where one has no TIME to tell them apart

A record with one CHAN, or none, is unchanged.

--records limits the edit to the records named, comma-separated or repeated;
--records-from reads them from a file, one xref per line, skipping blank
lines and lines starting with #; a file that lists none is an error. An xref
may be given without its @ delimiters. An xref the file does not define is an
error and nothing is written.

Every line but the CHAN lines removed and the lines under them is written
exactly as it was read, so a file with no repeated CHAN is written
byte-identical.

The report starts with a summary line, then lists, tab-separated:

  kept     xref, line, date and time
                          the CHAN a record keeps
  removed  xref, line, date and time
                          a CHAN removed from that record
  note     xref, line, note
                          a NOTE or SNOTE of the CHAN removed at line, its
                          text or pointer, which may say what the kept one
                          does not
  skipped  xref, lines, reason
                          a record left as read

With --redact-living, the dates and notes of a presumed-living person, and
of a family with one as a spouse, read Living; the file written is not
redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.`,
		Example: `  gedcom validate family.ged | grep CHAN
  gedcom keep-latest-chan family.ged -o out.ged
  gedcom keep-latest-chan family.ged --records @I1@,@F2@ -o out.ged
  gedcom keep-latest-chan --format json family.ged -o out.ged | jq .skipped`,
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
			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			report, err := keepLatestChan(res.Document, xrefs, opts)
			if err != nil {
				return err
			}
			report.Input, report.Output = args[0], out
			if err := writeOutput(cmd, out, res.Document); err != nil {
				return err
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				return writeJSON(w, report)
			}
			return writeKeepLatestChanText(w, report)
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().StringSlice("records", nil, "only the records with these xrefs; comma-separated or repeated")
	cmd.Flags().String("records-from", "", "only the records whose xrefs this file lists, one per line")
	return cmd
}

// keepLatestChan removes every CHAN but the latest from each record of doc,
// or of the records xrefs names when it is not nil, by editing their raw
// tags. A record whose CHAN lines cannot all be read, or tie, is skipped.
func keepLatestChan(doc *gedcom.Document, xrefs []string, opts livingOptions) (*keepLatestChanReport, error) {
	records := doc.Records
	named := []string{}
	if xrefs != nil {
		var err error
		if records, err = findRecords(doc, xrefs); err != nil {
			return nil, err
		}
		for _, record := range records {
			named = append(named, record.XRef)
		}
	}
	var hidden map[*gedcom.Record]bool
	if opts.redact {
		hidden = hiddenRecords(doc, presumedLiving(doc, opts.cfg))
	}
	report := &keepLatestChanReport{Records: named, Changed: []chanChange{}, Skipped: []chanSkip{}}

	done := map[*gedcom.Record]bool{}
	for _, record := range records {
		if done[record] {
			continue
		}
		done[record] = true
		chans := record.FindAll("CHAN")
		if len(chans) < 2 {
			continue
		}
		stamps, skip := readChanStamps(record, chans)
		if skip == nil {
			var latest *chanStamp
			if latest, skip = latestChan(stamps); latest != nil {
				kept := latest.line
				kept.Notes = nil // only a removed CHAN's notes are reported
				change := chanChange{XRef: record.XRef, Kept: kept, Removed: []chanLine{}}
				for _, s := range stamps {
					if s == latest {
						continue
					}
					change.Removed = append(change.Removed, s.line)
					if i := slices.Index(record.Tags, s.tag); i >= 0 {
						record.Tags = slices.Delete(record.Tags, i, i+len(record.Subtree(s.tag)))
					}
				}
				if hidden[record] {
					redactChanChange(&change)
				}
				report.Changed = append(report.Changed, change)
				continue
			}
		}
		skip.XRef = record.XRef
		report.Skipped = append(report.Skipped, *skip)
	}
	if len(report.Changed) > 0 {
		decoder.SyncEntities(doc)
	}
	return report, nil
}

// readChanStamps reads each of record's CHAN lines, or says which cannot be
// read.
func readChanStamps(record *gedcom.Record, chans []*gedcom.Tag) ([]*chanStamp, *chanSkip) {
	stamps := make([]*chanStamp, 0, len(chans))
	for _, c := range chans {
		s := &chanStamp{tag: c, line: chanLine{Line: c.LineNumber}}
		date := childTag(record, c, "DATE")
		if date != nil {
			s.line.Date = record.FullValue(date)
			if clock := childTag(record, date, "TIME"); clock != nil {
				s.line.Time = record.FullValue(clock)
				s.hasTime = true
			}
		}
		for _, note := range record.Subtree(c)[1:] {
			if note != nil && note.Level == c.Level+1 && (note.Tag == "NOTE" || note.Tag == "SNOTE") {
				s.line.Notes = append(s.line.Notes, record.FullValue(note))
			}
		}
		var ok bool
		s.date, ok = exactDate(s.line.Date)
		if ok && s.hasTime {
			s.clock, ok = timeOfDay(s.line.Time)
		}
		if !ok {
			return nil, &chanSkip{Reason: chanUnreadable, Lines: []int{c.LineNumber}}
		}
		stamps = append(stamps, s)
	}
	return stamps, nil
}

// exactDate is value parsed by gedcom-go when it is an exact date: a
// Gregorian day, month and year with no keyword, as CHAN.DATE holds.
func exactDate(value string) (*gedcom.Date, bool) {
	if value == "" {
		return nil, false
	}
	d, err := gedcom.ParseDate(value)
	if err != nil || d.Modifier != gedcom.ModifierNone || d.Calendar != gedcom.CalendarGregorian ||
		d.Day == 0 || d.Month == 0 || d.Year == 0 || d.IsBC || d.HasExtension() {
		return nil, false
	}
	return d, true
}

// timeOfDay is a TIME value, hh:mm[:ss[.fs]] with an optional trailing Z, as
// a duration since midnight.
func timeOfDay(value string) (time.Duration, bool) {
	value = strings.TrimSuffix(value, "Z")
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())), true
		}
	}
	return 0, false
}

// later reports whether a is known to be after b.
func (a *chanStamp) later(b *chanStamp) bool {
	if cmp := a.date.Compare(b.date); cmp != 0 {
		return cmp > 0
	}
	return a.hasTime && b.hasTime && a.clock > b.clock
}

// latestChan is the stamp later than every other, or, when there is none,
// the skip naming those that tie for the latest: each that no other is
// later than.
func latestChan(stamps []*chanStamp) (*chanStamp, *chanSkip) {
	var top []*chanStamp
	for _, s := range stamps {
		if !slices.ContainsFunc(stamps, func(o *chanStamp) bool { return o.later(s) }) {
			top = append(top, s)
		}
	}
	if len(top) == 1 {
		return top[0], nil
	}
	skip := &chanSkip{Reason: chanTie}
	for _, s := range top {
		skip.Lines = append(skip.Lines, s.line.Line)
	}
	return nil, skip
}

// redactChanChange replaces the dates, times and notes of c with Living.
func redactChanChange(c *chanChange) {
	redact := func(l *chanLine) {
		l.Date = redactedValue
		if l.Time != "" {
			l.Time = redactedValue
		}
		for i := range l.Notes {
			l.Notes[i] = redactedValue
		}
	}
	redact(&c.Kept)
	for i := range c.Removed {
		redact(&c.Removed[i])
	}
}

// chanSkipText is how the text report names each skip reason.
var chanSkipText = map[string]string{
	chanUnreadable: "CHAN not readable",
	chanTie:        "CHAN lines tie for the latest",
}

// writeKeepLatestChanText writes a summary line, each record changed with
// its CHAN kept and removed, then each record skipped.
func writeKeepLatestChanText(w io.Writer, r *keepLatestChanReport) error {
	removed := 0
	for _, c := range r.Changed {
		removed += len(c.Removed)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "wrote %s: %s removed from %s", outputName(r.Output), plural(removed, "CHAN", "CHAN"), plural(len(r.Changed), "record", "records"))
	if len(r.Skipped) > 0 {
		fmt.Fprintf(&b, ", %s skipped", plural(len(r.Skipped), "record", "records"))
	}
	b.WriteString("\n")
	stamp := func(l chanLine) string {
		return strings.TrimSpace(oneLine(l.Date + " " + l.Time))
	}
	for _, c := range r.Changed {
		fmt.Fprintf(&b, "  kept\t%s\tline %d\t%s\n", c.XRef, c.Kept.Line, stamp(c.Kept))
		for _, l := range c.Removed {
			fmt.Fprintf(&b, "  removed\t%s\tline %d\t%s\n", c.XRef, l.Line, stamp(l))
			for _, note := range l.Notes {
				fmt.Fprintf(&b, "  note\t%s\tline %d\t%s\n", c.XRef, l.Line, oneLine(note))
			}
		}
	}
	for _, s := range r.Skipped {
		lines := make([]string, len(s.Lines))
		for i, l := range s.Lines {
			lines[i] = fmt.Sprint(l)
		}
		word := "line "
		if len(lines) > 1 {
			word = "lines "
		}
		fmt.Fprintf(&b, "  skipped\t%s\t%s%s\t%s\n", s.XRef, word, strings.Join(lines, ", "), chanSkipText[s.Reason])
	}
	_, err := io.WriteString(w, b.String())
	return err
}
