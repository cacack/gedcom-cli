package cli

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/cacack/gedcom-go/v3/encoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/cacack/gedcom-go/v3/parser"
	"github.com/spf13/cobra"
)

// headerArg is the argument that names the header in 'gedcom get'.
const headerArg = "HEAD"

func newGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:        "get <file> <xref|HEAD|->...",
		SuggestFor: []string{"show"},
		Short:      "Print records by xref: a person, family, source or any other record, or the header",
		Long: `Print records by xref, in the order given, as the GEDCOM lines of each record.

An xref may be given without its @ delimiters. Xrefs are case-sensitive. An
xref the file does not define, or defines more than once, is an error, as in
'gedcom refs', and nothing is printed. "-" reads more
xrefs from stdin, separated by spaces or newlines, as for 'gedcom extract', and
prints those records where "-" stands among the arguments. Every word read is
taken as an xref, so feed it the xref column only, such as the JSON output of
'gedcom list' through jq -r '.items[].xref'. However many xrefs are given, the file
is read once.

HEAD, exactly, prints the header's lines instead, and may be given among the
xrefs; @HEAD@ is an xref. The header is printed as the file has it, even with
--redact-living: like a submitter record, it is never redacted, so check any
names in its lines yourself. 'gedcom put-header' takes the header back;
'gedcom put' replaces records only.

--format json lists the records under "records", each as a tree of its lines:
type (its level-0 tag: INDI, FAM, _CUSTOM; HEAD for the header), xref, value
and line (its line number in the file), then substructures, the lines
beneath it, each with tag, xref, value, pointer, line and substructures of
its own. A line holds a value or a pointer, and the other is null, as is an
empty value; a line's xref is null but for a malformed one the decoder
recovered. Values are as the file writes them, CONT and CONC lines included,
so every line the text output prints is there. A line --redact-living writes has a null line.`,
		Example: `  gedcom get family.ged @I1@
  gedcom get family.ged I1 F1
  gedcom get family.ged HEAD @U1@
  gedcom list --format json family.ged fam | jq -r '.items[].xref' | gedcom get family.ged -
  gedcom get --format json family.ged @I1@`,
		Args: minArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			xrefs, err := readXRefs(cmd.InOrStdin(), args[1:])
			if err != nil {
				return err
			}
			doc, _, err := openDocument(cmd, args[0])
			if err != nil {
				return err
			}
			selected, err := selectRecords(doc, xrefs)
			if err != nil {
				return err
			}
			if err := definedOnce(doc, args[0], selected); err != nil {
				return err
			}
			if format == formatJSON {
				return writeRecordsJSON(cmd.OutOrStdout(), doc, selected)
			}
			return writeRecordsText(cmd.OutOrStdout(), doc, selected)
		},
	}
}

// selectRecords resolves get's arguments, in order: each is the
// *gedcom.Header for HEAD, or the *gedcom.Record findRecords finds.
func selectRecords(doc *gedcom.Document, args []string) ([]any, error) {
	isHeader := func(arg string) bool { return arg == headerArg }
	records, err := findRecords(doc, slices.DeleteFunc(slices.Clone(args), isHeader))
	if err != nil {
		return nil, err
	}
	header := doc.Header
	if header == nil {
		header = &gedcom.Header{}
	}
	selected := make([]any, 0, len(args))
	for _, arg := range args {
		if isHeader(arg) {
			selected = append(selected, header)
			continue
		}
		selected = append(selected, records[0])
		records = records[1:]
	}
	return selected, nil
}

// definedOnce is an error naming each record of selected whose xref the file
// at in defines more than once: which of them the xref means is a guess.
func definedOnce(doc *gedcom.Document, in string, selected []any) error {
	defined := map[string]int{}
	for _, record := range doc.Records {
		defined[record.XRef]++
	}
	var twice []string
	for _, s := range selected {
		if record, ok := s.(*gedcom.Record); ok && defined[record.XRef] > 1 && !slices.Contains(twice, record.XRef) {
			twice = append(twice, record.XRef)
		}
	}
	if len(twice) > 0 {
		return fmt.Errorf("%s defines %s more than once", inputName(in), strings.Join(twice, ", "))
	}
	return nil
}

// findRecords resolves every xref, in order, before anything is written. An
// xref may be given without its @ delimiters.
func findRecords(doc *gedcom.Document, xrefs []string) ([]*gedcom.Record, error) {
	records := make([]*gedcom.Record, 0, len(xrefs))
	var missing []string
	for _, xref := range xrefs {
		// The argument as typed wins, so an xref the file itself malformed
		// stays reachable; otherwise missing delimiters are added.
		delimited := "@" + strings.Trim(xref, "@") + "@"
		record := doc.GetRecord(xref)
		if record == nil {
			record = doc.GetRecord(delimited)
		}
		if record == nil {
			missing = append(missing, delimited)
			continue
		}
		records = append(records, record)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no such record: %s", strings.Join(missing, ", "))
	}
	return records, nil
}

// recordJSON is get's JSON for a record or the header: its level-0 line, and
// the record's other lines beneath it as a tree of lineJSON. It is a generic
// tree of lines, not typed fields per record type, so it holds every line the
// text output prints, whatever its type or tag, and needs no code per record
// type; its keys are this package's, not the library's.
type recordJSON struct {
	Type          string      `json:"type"`
	XRef          optString   `json:"xref"`
	Value         optString   `json:"value"`
	Line          optInt      `json:"line"`
	Substructures []*lineJSON `json:"substructures"`
}

// lineJSON is one line beneath a record's level-0 line: its tag, its value or
// the pointer it holds, the xref the line itself carries (only a malformed one
// the decoder recovered), its line number in the file, and the lines beneath
// it. A line not read from the file, such as one --redact-living writes, has
// no line number.
type lineJSON struct {
	Tag           string      `json:"tag"`
	XRef          optString   `json:"xref"`
	Value         optString   `json:"value"`
	Pointer       optString   `json:"pointer"`
	Line          optInt      `json:"line"`
	Substructures []*lineJSON `json:"substructures"`
}

// getReport is get's JSON: one recordJSON per selected item.
type getReport struct {
	Records []*recordJSON `json:"records"`
}

// writeRecordsJSON writes a getReport of the selected items.
func writeRecordsJSON(w io.Writer, doc *gedcom.Document, selected []any) error {
	out := make([]*recordJSON, len(selected))
	for i, item := range selected {
		var err error
		if out[i], err = newRecordJSON(doc, item); err != nil {
			return err
		}
	}
	return writeJSON(w, getReport{Records: out})
}

// newRecordJSON builds item's recordJSON from the lines it was read from. An
// item with none, such as a record --redact-living replaced, is built from the
// lines the text output writes for it instead.
func newRecordJSON(doc *gedcom.Document, item any) (*recordJSON, error) {
	var root *recordJSON
	var tags []*gedcom.Tag
	switch item := item.(type) {
	case *gedcom.Header:
		root, tags = &recordJSON{Type: headerArg, Line: optInt(item.LineNumber)}, item.Tags
	case *gedcom.Record:
		root = &recordJSON{Type: string(item.Type), XRef: optString(item.XRef), Value: optString(item.Value), Line: optInt(item.LineNumber)}
		tags = item.Tags
	}
	// A record --redact-living replaced has no tags: redactDocument
	// (living.go) clears them, so its lines come from the redacted entity.
	// Were a hidden record to keep its tags, they would be written here.
	if len(tags) == 0 {
		encoded, err := encodedRecordJSON(doc, item)
		// A record that is only its level-0 line, as read, keeps its line
		// number; a redacted one writes lines or a value the file lacks.
		if err != nil || len(encoded.Substructures) > 0 || encoded.Value != root.Value {
			return encoded, err
		}
	}
	root.Substructures = lineTree(doc, tags)
	return root, nil
}

// encodedRecordJSON builds item's recordJSON from the lines writeRecordsText
// writes for it, which have no line numbers in the file.
func encodedRecordJSON(doc *gedcom.Document, item any) (*recordJSON, error) {
	var buf bytes.Buffer
	if err := writeRecordsText(&buf, doc, []any{item}); err != nil {
		return nil, err
	}
	lines, err := parser.NewParser().Parse(&buf)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("record encoded to no lines")
	}
	tags := make([]*gedcom.Tag, len(lines)-1)
	for i, l := range lines[1:] {
		tags[i] = &gedcom.Tag{Level: l.Level, Tag: l.Tag, Value: l.Value, XRef: l.XRef}
	}
	return &recordJSON{Type: lines[0].Tag, XRef: optString(lines[0].XRef), Value: optString(lines[0].Value), Substructures: lineTree(doc, tags)}, nil
}

// lineTree nests tags, in document order, by level: each line goes beneath the
// nearest line before it with a lower level. A value the document reads as a
// pointer is the line's pointer instead. The result is never nil, so that no
// lines is [] in JSON.
func lineTree(doc *gedcom.Document, tags []*gedcom.Tag) []*lineJSON {
	roots := []*lineJSON{}
	var open []*lineJSON
	var levels []int
	for _, tag := range tags {
		if tag == nil {
			continue
		}
		line := &lineJSON{Tag: tag.Tag, XRef: optString(tag.XRef), Line: optInt(tag.LineNumber), Substructures: []*lineJSON{}}
		if doc.IsRecordPointer(tag.Value) || doc.IsNullPointer(tag.Value) {
			line.Pointer = optString(tag.Value)
		} else {
			line.Value = optString(tag.Value)
		}
		for len(levels) > 0 && levels[len(levels)-1] >= tag.Level {
			open, levels = open[:len(open)-1], levels[:len(levels)-1]
		}
		if len(open) == 0 {
			roots = append(roots, line)
		} else {
			parent := open[len(open)-1]
			parent.Substructures = append(parent.Substructures, line)
		}
		open, levels = append(open, line), append(levels, tag.Level)
	}
	return roots
}

// writeRecordsText writes the header's lines, or each record's, as Encode
// would write them within doc, with no trailer.
func writeRecordsText(w io.Writer, doc *gedcom.Document, selected []any) error {
	for _, item := range selected {
		switch item := item.(type) {
		case *gedcom.Header:
			if err := encodeHeader(w, item); err != nil {
				return err
			}
		case *gedcom.Record:
			if err := encoder.EncodeRecord(w, doc, item, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// encodeHeader writes the header's lines as Encode would write them.
func encodeHeader(w io.Writer, h *gedcom.Header) error {
	// A stream encoder writes the header Encode writes. It is left without
	// its trailer, so it is flushed rather than closed.
	enc := encoder.NewStreamEncoder(w)
	if err := enc.WriteHeader(h); err != nil {
		return err
	}
	return enc.Flush()
}
