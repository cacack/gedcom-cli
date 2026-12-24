package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// eventRow is one row of an add-event table.
type eventRow struct {
	line   int // in the table, the header being line 1
	xref   string
	tag    string
	date   *gedcom.Date
	source string // "" for no citation
	page   string
}

// addEventReport is what add-event did: the events added and refused, and
// the findings that stopped the write.
type addEventReport struct {
	writeReport
	Table string `json:"table"`
	// Added is the number of events added, Citations the SOUR lines under
	// them.
	Added          int          `json:"events_added"`
	Citations      int          `json:"citations_added"`
	RecordsChanged int          `json:"records_changed"`
	Events         []tableEvent `json:"events"`
	// Refused is each event not added because its record has an event of
	// that tag already.
	Refused  []tableEvent   `json:"refused"`
	Counts   severityCounts `json:"counts"`
	Findings []finding      `json:"findings"`
}

// tableEvent is one event a table asks for: the rows that share a record,
// tag and date.
type tableEvent struct {
	XRef      string          `json:"xref"`
	Tag       string          `json:"tag"`
	Date      string          `json:"date"`
	Citations []eventCitation `json:"citations"`
	// Rows are the table lines of the event's rows.
	Rows []int `json:"rows"`
	// Existing, for a refused event, is the input line of the record's
	// first event of that tag, or 0 (null in JSON) when it is not in the
	// input; ExistingRows are then the table lines of the earlier event of
	// the table that added it. Both are empty for an added event.
	Existing     optInt `json:"existing_line"`
	ExistingRows []int  `json:"existing_rows"`

	record *gedcom.Record
}

// eventCitation is a SOUR line under an added event, and its PAGE.
type eventCitation struct {
	Source string    `json:"source"`
	Page   optString `json:"page"`
}

func newAddEventCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add-event <file> <table.tsv> -o <out>",
		Short: "Add dated, cited events to records from a table, writing a new file",
		Long: `Add an event, with its DATE and source citations, to each record a table
names, and write the result to --output. The input file is never changed. It
is the bulk edit for events read off a register or ledger: a marriage, a
divorce or a burial, each with the source it came from.

The table is tab-separated, with a header row naming its columns:

  xref    the record to add the event to, such as @F12@ (required)
  tag     the event's tag, such as BIRT, DEAT, MARR or DIV (required)
  date    the event's DATE, a date gedcom-go parses, such as 3 MAY 1901,
          JUN 1922 or ABT 1850 (required)
  source  the xref of a SOUR record the event cites, such as @S4@
  page    the citation's PAGE, such as "Ledger, row 17"; needs a source

Other columns are ignored. Cells are not quoted. Blank lines and lines
starting with # are skipped, before the header row too. Rows with the same xref,
tag and date are one event, with a citation for each row that names a
source, in table order. A row with no xref, tag or date, a tag that is not a
tag, a date gedcom-go does not parse, a page with no source, or a row that
repeats an earlier one is reported with its line, the exit code is 3 and
nothing is written. So is a row whose xref names no record in the file, or
whose source names no SOUR record.

An event is added at the end of its record, as these lines:

  1 <tag>
  2 DATE <date>
  2 SOUR <source>
  3 PAGE <page>

The date is written as the file's version writes a DATE, with capital months
and keywords and, in a 7.0 file, no leading zeros, as rewrite-dates writes it:
"3 May 1901" is written 3 MAY 1901. A page is written as given: write an "@"
in it as @@ where the version requires it, as move-value takes a prefix. A
long page is continued on CONC lines in a 5.x file.

An event is refused when its record already has a level-1 line of that tag,
in the input or added by an earlier event of the table: the report names it
and the input line of the event already there (JSON existing_line), or the
table rows of the earlier event (JSON existing_rows), and the other events
are still added. --repeat adds it anyway, as a second event of that tag.

The command decides nothing: whether a tag is an event the record can hold is
gedcom-go's grammar check to say. Before writing, the output is validated
against the file's GEDCOM version, so MARR on an individual, BIRT on a family,
or a date the version does not allow adds a finding the input did not have,
and writes nothing with exit code 1, the findings reported. A record the edit
leaves unreferenced (UNREFERENCED_RECORD) does not stop it. Every other line
is written exactly as it was read, so a table with no rows writes the file
byte-identical.

The report gives the events added, the citations under them and the records
changed (JSON events_added, citations_added and records_changed), then one
line per event: added or refused, the record, tag, date, number of citations
and table rows (JSON "events" and "refused", each with xref, tag, date,
citations, each a source and page, null when none, rows, existing_line and
existing_rows). With --redact-living, the date and pages
of an event of a presumed-living person read Living, as does a finding about
one; the file written is not redacted.

-o is required and may not name file or table.tsv. An existing output file
is replaced only once the whole result is written. With -o - the GEDCOM goes
to stdout and the report to stderr.`,
		Example: `  printf 'xref\ttag\tdate\tsource\tpage\n@F12@\tMARR\t3 MAY 1901\t@S4@\tLedger, row 17\n@I3@\tBURI\t1910\t\t\n' > events.tsv
  gedcom add-event family.ged events.tsv -o out.ged
  gedcom add-event --repeat --format json family.ged events.tsv -o out.ged | jq .events`,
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
			repeat, err := cmd.Flags().GetBool("repeat")
			if err != nil {
				return err
			}
			out, err := outputPath(cmd, args[0], args[1])
			if err != nil {
				return err
			}
			table, err := readEventTable(args[1])
			if err != nil {
				return err
			}
			report, editErr := addEvents(args[0], args[1], table, repeat, opts, func(doc *gedcom.Document) error {
				return writeOutput(cmd, out, doc)
			})
			if report == nil {
				return editErr
			}
			report.Input, report.Table, report.Output = inputName(args[0]), args[1], outputName(out)
			if editErr != nil {
				editErr = fmt.Errorf("%w; %s not written", editErr, outputName(out))
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				err = writeJSON(w, report)
			} else {
				err = writeAddEventText(w, report)
			}
			if err != nil {
				return err
			}
			return editErr
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().Bool("repeat", false, "add an event even to a record that already has one of that tag")
	return cmd
}

// readEventTable reads an add-event table, reporting every malformed row.
func readEventTable(name string) ([]eventRow, error) {
	f, err := os.Open(filepath.Clean(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var rows []eventRow
	var errs []string
	fail := func(n int, format string, a ...any) {
		errs = append(errs, fmt.Sprintf("%s line %d: %s", name, n, fmt.Sprintf(format, a...)))
	}
	var columns map[string]int
	seen := map[[5]string]int{}
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		line, ok := tableLine(scanner.Text())
		if !ok {
			continue
		}
		cells := strings.Split(line, "\t")
		if columns == nil {
			if columns, err = eventColumns(cells); err != nil {
				fail(n, "%v", err)
				break
			}
			continue
		}
		cell := func(column string) string {
			if i, ok := columns[column]; ok && i < len(cells) {
				return cells[i]
			}
			return ""
		}
		row := eventRow{line: n, xref: cell("xref"), tag: cell("tag"), source: cell("source"), page: cell("page")}
		date := cell("date")
		switch {
		case row.xref == "":
			fail(n, "no xref")
			continue
		case row.tag == "":
			fail(n, "no tag")
			continue
		case !tagPattern.MatchString(row.tag) || isContinuation(row.tag):
			fail(n, "invalid tag %q", row.tag)
			continue
		case date == "":
			fail(n, "no date")
			continue
		case row.page != "" && row.source == "":
			fail(n, "a page needs a source")
			continue
		}
		if row.date, err = gedcom.ParseDate(date); err != nil {
			fail(n, "date %q: %v", date, err)
			continue
		}
		key := [5]string{row.xref, row.tag, date, row.source, row.page}
		if first, ok := seen[key]; ok {
			fail(n, "repeats line %d", first)
			continue
		}
		seen[key] = n
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n"))
	}
	return rows, nil
}

// eventColumns maps the columns an add-event table's header names to their
// index. It needs xref, tag and date. Columns of other names are ignored,
// and may repeat.
func eventColumns(header []string) (map[string]int, error) {
	columns := map[string]int{}
	for i, name := range header {
		if !slices.Contains([]string{"xref", "tag", "date", "source", "page"}, name) {
			continue
		}
		if _, ok := columns[name]; ok {
			return nil, fmt.Errorf("column %q is named twice", name)
		}
		columns[name] = i
	}
	if !hasColumn(columns, "xref") || !hasColumn(columns, "tag") || !hasColumn(columns, "date") {
		return nil, errors.New(`want a header row naming "xref", "tag" and "date" columns, and "source" and "page" as needed`)
	}
	return columns, nil
}

// addEvents adds the table's events to the file at in and, when validation
// finds nothing new, writes the result with write. It returns the report
// once the file is read and every row's records are found, with an error
// when the write was stopped.
func addEvents(in, tableName string, table []eventRow, repeat bool, opts livingOptions, write func(*gedcom.Document) error) (*addEventReport, error) {
	res, err := decodeForWrite(in)
	if err != nil {
		return nil, err
	}
	doc := res.Document
	var version gedcom.Version
	if doc.Header != nil {
		version = doc.Header.Version
	}
	events, err := groupEvents(doc, tableName, table, version)
	if err != nil {
		return nil, err
	}
	hidden := hiddenRecords(doc, presumedLiving(doc, opts.cfg))
	before := validationKeys(doc)
	report := &addEventReport{Events: []tableEvent{}, Refused: []tableEvent{}, Findings: []finding{}}

	// added is, per record, the tags an earlier event of the table added,
	// each with that event's table lines.
	added := map[*gedcom.Record]map[string][]int{}
	changed := map[*gedcom.Record]bool{}
	for _, e := range events {
		existing := e.record.Find(e.Tag)
		rows, byTable := added[e.record][e.Tag]
		if !repeat && (existing != nil || byTable) {
			// An event the table added is found too, with no line number.
			if byTable {
				e.ExistingRows = rows
			} else {
				e.Existing = optInt(existing.LineNumber)
			}
			report.Refused = append(report.Refused, e)
			continue
		}
		addEvent(e, version)
		if added[e.record] == nil {
			added[e.record] = map[string][]int{}
		}
		added[e.record][e.Tag] = e.Rows
		changed[e.record] = true
		report.Events = append(report.Events, e)
		report.Citations += len(e.Citations)
	}
	report.Added = len(report.Events)
	report.RecordsChanged = len(changed)
	if opts.redact {
		redactEvents(report.Events, hidden)
		redactEvents(report.Refused, hidden)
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

// groupEvents finds each row's record and source in doc, and joins the rows
// that share a record, tag and date, as version writes it, into one event,
// in the order of their first row. A row whose record or source is missing,
// or that repeats a citation of its event, is an error, reported by line.
func groupEvents(doc *gedcom.Document, tableName string, table []eventRow, version gedcom.Version) ([]tableEvent, error) {
	type key struct {
		record    *gedcom.Record
		tag, date string
	}
	index := map[key]int{}
	var events []tableEvent
	var errs []string
	for _, row := range table {
		fail := func(format string, a ...any) {
			errs = append(errs, fmt.Sprintf("%s line %d: %s", tableName, row.line, fmt.Sprintf(format, a...)))
		}
		records, err := findRecords(doc, []string{row.xref})
		if err != nil {
			fail("%v", err)
			continue
		}
		cite := eventCitation{Page: optString(row.page)}
		if row.source != "" {
			sources, err := findRecords(doc, []string{row.source})
			if err != nil {
				fail("source: %v", err)
				continue
			}
			if !sources[0].IsSource() {
				fail("source %s is a %s record; want a SOUR record", sources[0].XRef, sources[0].Type)
				continue
			}
			cite.Source = sources[0].XRef
		}
		k := key{records[0], row.tag, row.date.WrittenForm(version)}
		i, ok := index[k]
		if !ok {
			i = len(events)
			index[k] = i
			events = append(events, tableEvent{XRef: k.record.XRef, Tag: k.tag, Date: k.date, Citations: []eventCitation{}, ExistingRows: []int{}, record: k.record})
		}
		e := &events[i]
		e.Rows = append(e.Rows, row.line)
		if cite.Source == "" {
			continue
		}
		if slices.Contains(e.Citations, cite) {
			fail("repeats a citation of %s %s %s", e.XRef, e.Tag, e.Date)
			continue
		}
		e.Citations = append(e.Citations, cite)
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n"))
	}
	return events, nil
}

// addEvent adds e's lines at the end of its record, through gedcom-go's
// record edits, so its DATE and PAGE are split as version writes them.
func addEvent(e tableEvent, version gedcom.Version) {
	record := e.record
	event := &gedcom.Tag{Level: 1, Tag: e.Tag}
	record.Tags = append(record.Tags, event)
	record.SetChild(event, "DATE", e.Date, version)
	for _, c := range e.Citations {
		sour := &gedcom.Tag{Level: 2, Tag: "SOUR", Value: c.Source}
		record.Tags = append(record.Tags, sour)
		if c.Page != "" {
			record.SetChild(sour, "PAGE", string(c.Page), version)
		}
	}
}

// redactEvents replaces the date and pages of each event of a hidden record
// with Living.
func redactEvents(events []tableEvent, hidden map[*gedcom.Record]bool) {
	for i := range events {
		e := &events[i]
		if !hidden[e.record] {
			continue
		}
		e.Date = redactedValue
		for j := range e.Citations {
			if e.Citations[j].Page != "" {
				e.Citations[j].Page = redactedValue
			}
		}
	}
}

// writeAddEventText writes a summary line, one line per event added or
// refused, then the findings that stopped the write.
func writeAddEventText(w io.Writer, r *addEventReport) error {
	var b strings.Builder
	if r.Written {
		fmt.Fprintf(&b, "wrote %s: ", outputName(r.Output))
	} else {
		fmt.Fprintf(&b, "%s not written: ", outputName(r.Output))
	}
	fmt.Fprintf(&b, "%s added, %s, %s changed, %d refused\n", plural(r.Added, "event", "events"),
		plural(r.Citations, "citation", "citations"), plural(r.RecordsChanged, "record", "records"), len(r.Refused))
	for _, e := range r.Events {
		fmt.Fprintf(&b, "  added\t%s\t%s\t%s\t%s\t%s\n", oneLine(e.XRef), e.Tag, oneLine(e.Date),
			plural(len(e.Citations), "citation", "citations"), tableRows(e.Rows))
	}
	for _, e := range r.Refused {
		has := "has " + e.Tag
		if e.Existing > 0 {
			has = fmt.Sprintf("has %s at line %d", e.Tag, e.Existing)
		}
		fmt.Fprintf(&b, "  refused\t%s\t%s\t%s\t%s\t%s\n", oneLine(e.XRef), e.Tag, oneLine(e.Date), has, tableRows(e.Rows))
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		return nil
	}
	return writeFindingGroups(w, r.Counts, r.Findings)
}

// tableRows names table lines: "row 2", or "rows 4, 5".
func tableRows(lines []int) string {
	s := make([]string, len(lines))
	for i, n := range lines {
		s[i] = fmt.Sprint(n)
	}
	if len(lines) == 1 {
		return "row " + s[0]
	}
	return "rows " + strings.Join(s, ", ")
}
