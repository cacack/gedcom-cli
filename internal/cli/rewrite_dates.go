package cli

import (
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// rewriteDatesReport is what rewrite-dates did.
type rewriteDatesReport struct {
	writeReport
	// Rewritten is the number of DATE lines whose value changed.
	Rewritten      int `json:"rewritten"`
	RecordsChanged int `json:"records_changed"`
	// Dates is each DATE line rewritten, in file order.
	Dates []rewrittenDate `json:"dates"`
	// Skipped is each DATE line left as written because its value is not a
	// date the command can rewrite, in file order.
	Skipped []skippedDate `json:"skipped"`
}

// rewrittenDate is a DATE line whose value changed.
type rewrittenDate struct {
	XRef string `json:"xref"`
	Line int    `json:"line"`
	Old  string `json:"before"`
	New  string `json:"after"`
}

// skippedDate is a DATE line left as written, and why.
type skippedDate struct {
	XRef   string `json:"xref"`
	Line   int    `json:"line"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

func newRewriteDatesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rewrite-dates <file> -o <out>",
		Short: "Rewrite DATE values with capital months and keywords and no leading zeros, writing a new file",
		Long: `Rewrite every DATE value that is a date into the form GEDCOM 7.0 writes it
in, and write the result to --output. The input file is never changed. It is
the bulk edit for a file converted from 5.5.1 or exported by a program that
writes "7 Jun 1882", "abt 1923" or "07 JUN 1882", which the decoder reads but
a 7.0 file may not hold.

Two differences are rewritten, and nothing else:

  letter case    a month, a keyword (ABT, CAL, EST, BEF, AFT, BET ... AND,
                 FROM ... TO, INT) and an epoch are written in capitals:
                 "abt 7 Jun 1882" becomes "ABT 7 JUN 1882"
  leading zeros  a day or year loses them, in a GEDCOM 7.0 file only:
                 "07 JUN 1882" becomes "7 JUN 1882"

The form is the specification's (FamilySearch GEDCOM 7.0.18). In its date
grammar, section 2.4, every keyword and calendar is a case-sensitive string
(%s"ABT", %s"BET", %s"FROM", %s"JULIAN" ...; section 1.1: "Literal strings
are case-insensitive unless they are preceded by %s"), and a month is a tag
(month = stdTag / extTag), which section 1.3 writes in capitals (stdTag =
ucletter *tagchar). A day and a year are an Integer, of which section 2.2
says: "Leading zeros have no semantic meaning and should be omitted."

A 5.5 or 5.5.1 file has its letter case rewritten and keeps its leading
zeros. GEDCOM 5.5.1 gives the months and keywords in capitals too, and reads
them in either case ("All controlled line_value choices should be considered
as case insensitive", p. 21), so capitals change nothing there. It does not
advise against leading zeros, and its YEAR is three or four characters
(p. 65), so the year 96 is written 096. docs/spec-references.md quotes the
passages. The two differences are not separate switches: a file's version
settles which apply.

A value is rewritten only when gedcom-go parses it as a date, and parses the
rewritten value to the same date: only the spelling changes. The spacing
between its words, the form of a calendar (@#DJULIAN@ or JULIAN) and
everything else about it stay as written. Every other DATE value is left as
it is and reported as skipped, with its xref, its input line and the reason:

  not-a-date   gedcom-go does not parse it: "7 June 1882", "about 1923",
               "1882-06-07", or a calendar in lower case ("julian 1700")
  phrase       a 5.5.1 phrase in parentheses: "(in the spring)"
  continued    the line holds only part of the value, the rest on CONC or
               CONT lines

A DATE with no value is not a date to rewrite and is not reported. The phrase
of a 5.5.1 interpreted date is kept as written: "int 1850 (about then)"
becomes "INT 1850 (about then)". Turning a skipped value into a date is an
edit for 'gedcom put'.

Only lines tagged DATE in records are read. The header's DATE, a 7.0 sort
date (SDATE), an extension tag that holds a date (_DATE), and the PHRASE and
TIME under a DATE are never changed. Every other line is written exactly as
it was read, with the file's encoding, byte order mark and line endings, so a
file already in the form is written byte-identical and the report says 0
rewritten.

The report gives the DATE lines rewritten, the lines skipped and the records
changed; with --format json it also gives each rewritten line's xref, input
line, old value and new value ("dates"), and each skipped line's xref, line,
value and reason ("skipped"). With --redact-living, the values of a
presumed-living person, and of a family with one as a spouse, read Living;
the file written is not redacted.

-o is required and may not name file. An existing output file is replaced
only once the whole result is written. With -o - the GEDCOM goes to stdout
and the report to stderr.`,
		Example: `  gedcom rewrite-dates family.ged -o out.ged
  gedcom rewrite-dates --format json family.ged -o out.ged | jq -r '.skipped[] | [.xref, .line, .value] | @tsv'
  gedcom rewrite-dates --format json family.ged -o out.ged | jq -r '.dates[] | [.before, .after] | @tsv' | sort -u`,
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
			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			report := rewriteDates(res.Document, opts)
			report.Input, report.Output = inputName(args[0]), outputName(out)
			if err := writeOutput(cmd, out, res.Document); err != nil {
				return err
			}
			report.Written = true
			w := reportWriter(cmd, out)
			if format == formatJSON {
				return writeJSON(w, report)
			}
			return writeRewriteDatesText(w, report)
		},
	}
	addOutputFlag(cmd)
	return cmd
}

// rewriteDates rewrites the DATE lines of doc's records into the written form
// by editing their raw tags, as places apply does.
func rewriteDates(doc *gedcom.Document, opts livingOptions) *rewriteDatesReport {
	report := &rewriteDatesReport{Dates: []rewrittenDate{}, Skipped: []skippedDate{}}
	// Leading zeros are the 7.0 rule; a 5.x year may need them.
	stripZeros := doc.Header != nil && doc.Header.Version == gedcom.Version70
	var hidden map[*gedcom.Record]bool
	if opts.redact {
		hidden = hiddenRecords(doc, presumedLiving(doc, opts.cfg))
	}
	shown := func(record *gedcom.Record, value string) string {
		if hidden[record] {
			return redactedValue
		}
		return value
	}
	for _, record := range doc.Records {
		changed := false
		for _, tag := range record.Tags {
			if tag == nil || tag.Tag != "DATE" || tag.Value == "" {
				continue
			}
			written, reason := writtenDate(tag.Value, stripZeros)
			if childTag(record, tag, "CONC") != nil || childTag(record, tag, "CONT") != nil {
				reason = "continued"
			}
			switch {
			case reason != "":
				report.Skipped = append(report.Skipped, skippedDate{XRef: record.XRef, Line: tag.LineNumber, Value: shown(record, tag.Value), Reason: reason})
			case written != tag.Value:
				report.Dates = append(report.Dates, rewrittenDate{XRef: record.XRef, Line: tag.LineNumber, Old: shown(record, tag.Value), New: shown(record, written)})
				tag.Value = written
				changed = true
			}
		}
		if changed {
			report.RecordsChanged++
		}
	}
	report.Rewritten = len(report.Dates)
	return report
}

// dateWord is a word of a DATE value: a day, month, year, keyword, calendar
// or epoch.
var dateWord = regexp.MustCompile(`\S+`)

// writtenDate is value with its words in capitals and, with stripZeros, no
// leading zeros on a day or year. reason says why value is skipped instead,
// "" when it is not. gedcom-go's parser decides what is a date, and the
// rewritten value must parse to the date value parses to.
func writtenDate(value string, stripZeros bool) (written, reason string) {
	date, err := gedcom.ParseDate(value)
	switch {
	case err != nil:
		return "", "not-a-date"
	case date.IsPhrase:
		return "", "phrase"
	}
	// The phrase of an interpreted date, "INT 1850 (text)", is not a word of
	// the date.
	words, phrase := value, ""
	if i := strings.IndexByte(value, '('); i >= 0 {
		words, phrase = value[:i], value[i:]
	}
	written = dateWord.ReplaceAllStringFunc(words, func(word string) string {
		if strings.Trim(word, "0123456789") != "" {
			return strings.ToUpper(word)
		}
		// A day or a year; "1750/51" is neither, and keeps its zeros.
		if stripZeros {
			return strings.TrimLeft(word, "0")
		}
		return word
	}) + phrase
	if rewritten, err := gedcom.ParseDate(written); err != nil || !sameDate(date, rewritten) {
		return "", "rewriting it would change the date"
	}
	return written, ""
}

// sameDate reports whether a and b are the same date, whatever their text:
// every parsed field but Original is equal.
func sameDate(a, b *gedcom.Date) bool {
	return reflect.DeepEqual(withoutOriginal(a), withoutOriginal(b))
}

// withoutOriginal is a copy of d, and of the end of its range, with no
// Original.
func withoutOriginal(d *gedcom.Date) *gedcom.Date {
	if d == nil {
		return nil
	}
	c := *d
	c.Original = ""
	c.EndDate = withoutOriginal(d.EndDate)
	return &c
}

// writeRewriteDatesText writes a summary line, then one line per DATE left as
// written.
func writeRewriteDatesText(w io.Writer, r *rewriteDatesReport) error {
	var b strings.Builder
	fmt.Fprintf(&b, "wrote %s: %d DATE rewritten, %d skipped, %s changed\n",
		outputName(r.Output), r.Rewritten, len(r.Skipped), plural(r.RecordsChanged, "record", "records"))
	for _, s := range r.Skipped {
		fmt.Fprintf(&b, "  skipped\t%s\tline %d\t%s\t%s\n", oneLine(s.XRef), s.Line, s.Reason, oneLine(s.Value))
	}
	_, err := io.WriteString(w, b.String())
	return err
}
