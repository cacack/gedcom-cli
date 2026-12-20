package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

func newRefsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "refs <file> <xref|->...",
		Short: "List the pointers to records by xref: who uses this source, media record or person",
		Long: `List every pointer to the records given by xref, one per line: the record
holding it, the tag path to it and the record it points at, tab-separated, as
'gedcom delete' reports the pointers that stop it. "-" stands for the header
(in --format json, a "from" of null). Pointers are found at any depth
(INDI.BIRT.SOUR.OBJE) and in the header; a pointer a record holds to itself is
not listed. Nothing is changed.

An xref may be given without its @ delimiters. "-" reads more xrefs from
stdin, separated by spaces or newlines, as for 'gedcom get'. However many
xrefs are given, the file is read once. The pointers are listed by xref in
the order given, each xref once, then in file order.

A record nothing points at lists nothing, with exit code 0. An xref the file
does not define, or defines more than once, is an error, and nothing is
listed.

--format json lists the pointers under "references", as 'gedcom delete' does,
each with the keys from, path and to. Without --media, --redact-living does not change the
output: it is xrefs and tag paths only.

--media takes source xrefs and lists, instead, the media links under their
citations: one line per OBJE pointer under a SOUR line citing the source,
with the record holding the citation, the tag path to the OBJE line, the
source, the media record and the citation's PAGE (empty when it has none),
tab-separated; "-" stands for the header or a record with no xref (in --format
json, a "from" of null; the path tells them apart). The PAGE is its first, with CONT and CONC folded in, as written
in the file ("@@" stays escaped). An OBJE that is no pointer (an inline media
link, or 7.0's @VOID@) is not listed; a source cited with no OBJE under its
citations lists nothing. An xref that is not a source is an error. --format
json lists them under "links", each with the keys from, path, source, media
and page (null when the citation has none). With --redact-living,
the PAGE of a citation a living person or their family holds reads
Living.`,
		Example: `  gedcom refs family.ged @O1@
  gedcom refs family.ged S1 R1
  gedcom list --format json family.ged obje | jq -r '.items[].xref' | gedcom refs family.ged -
  gedcom refs --format json family.ged @S1@ | jq -r '.references[].from'
  gedcom refs --media family.ged @S1@`,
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
			media, err := cmd.Flags().GetBool("media")
			if err != nil {
				return err
			}
			// Decoded unredacted, like delete: the output is xrefs and tag
			// paths, which redaction would only cut short.
			doc, err := decodeFile(args[0])
			if err != nil {
				return err
			}
			if media {
				opts, err := readLivingOptions(cmd)
				if err != nil {
					return err
				}
				links, err := findCitationMedia(doc, args[0], xrefs, opts)
				if err != nil {
					return err
				}
				if format == formatJSON {
					return writeJSON(cmd.OutOrStdout(), refsMediaReport{Links: links})
				}
				return writeCitationMediaText(cmd.OutOrStdout(), links)
			}
			pointers, err := findPointers(doc, args[0], xrefs)
			if err != nil {
				return err
			}
			if format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), refsReport{References: pointers})
			}
			return writeRefsText(cmd.OutOrStdout(), pointers)
		},
	}
	cmd.Flags().Bool("media", false, "for source xrefs, list the media links under their citations, with each citation's PAGE")
	return cmd
}

// refsReport is refs' JSON: the pointers to the records given.
type refsReport struct {
	References []pointer `json:"references"`
}

// refsMediaReport is refs --media's JSON: the media links under the
// citations of the sources given.
type refsMediaReport struct {
	Links []citationMedia `json:"links"`
}

// citationMedia is one media link under a citation of a source.
type citationMedia struct {
	// From is the record holding the citation, or "" (null in JSON) for the
	// header or a record with no xref.
	From optString `json:"from"`
	// Path is the tag path to the OBJE line, such as INDI.DEAT.SOUR.OBJE.
	Path   string `json:"path"`
	Source string `json:"source"`
	Media  string `json:"media"`
	// Page is the citation's PAGE, "" (null in JSON) when it has none.
	Page optString `json:"page"`
}

// findCitationMedia is every media link under a citation of the sources named
// by xrefs in doc, read from the file at in, by source in the order given,
// each once, then in file order. With --redact-living, the PAGE of a citation
// a hidden record holds is replaced.
func findCitationMedia(doc *gedcom.Document, in string, xrefs []string, opts livingOptions) ([]citationMedia, error) {
	records, err := findRecords(doc, xrefs)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if record.Type != gedcom.RecordTypeSource {
			return nil, fmt.Errorf("--media takes source records: %s is %s", record.XRef, record.Type)
		}
		// The library indexes one record per xref; another with the same
		// xref would make the source ambiguous.
		if n := countXRef(doc, record.XRef); n > 1 {
			return nil, fmt.Errorf("%s defines %s more than once", inputName(in), record.XRef)
		}
	}
	// A citation is hidden by the record its line falls in, not only by its
	// holder's xref, which may be missing or name another record.
	inHidden := func(gedcom.CitationRef) bool { return false }
	if opts.redact {
		hidden := hiddenRecords(doc, presumedLiving(doc, opts.cfg))
		inLines := hiddenLines(doc, hidden)
		inHidden = func(c gedcom.CitationRef) bool {
			return hidden[doc.GetRecord(c.XRef)] || inLines(c.Tag.LineNumber)
		}
	}
	links := []citationMedia{}
	seen := make(map[string]bool, len(records))
	for _, record := range records {
		source := record.XRef
		if seen[source] {
			continue
		}
		seen[source] = true
		for _, citation := range doc.Citations(source) {
			page := citation.Page
			if inHidden(citation) {
				page = redactedValue
			}
			path := strings.Join(append(slices.Clone(citation.Path), "OBJE"), ".")
			for _, media := range citation.MediaXRefs {
				links = append(links, citationMedia{From: optString(citation.XRef), Path: path, Source: source, Media: media, Page: optString(page)})
			}
		}
	}
	return links, nil
}

// countXRef is how many of doc's records carry xref.
func countXRef(doc *gedcom.Document, xref string) int {
	n := 0
	for _, record := range doc.Records {
		if record.XRef == xref {
			n++
		}
	}
	return n
}

// writeCitationMediaText writes one media link per line: holder ("-" for the
// header or a record with no xref), tag path, source, media record and PAGE, tab-separated.
func writeCitationMediaText(w io.Writer, links []citationMedia) error {
	var b strings.Builder
	for _, l := range links {
		from := string(l.From)
		if from == "" {
			from = "-"
		}
		fmt.Fprintln(&b, strings.Join([]string{oneLine(from), oneLine(l.Path), oneLine(l.Source), oneLine(l.Media), oneLine(string(l.Page))}, "\t"))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// findPointers is every pointer to the records named by xrefs in doc, read
// from the file at in, by record in the order given, each once.
func findPointers(doc *gedcom.Document, in string, xrefs []string) ([]pointer, error) {
	records, err := findRecords(doc, xrefs)
	if err != nil {
		return nil, err
	}
	pointers := []pointer{}
	seen := make(map[string]bool, len(records))
	for _, record := range records {
		xref := record.XRef
		if seen[xref] {
			continue
		}
		seen[xref] = true
		// RemoveRecord reports the pointers left to a record. It is called
		// on a copy with its own record list and index, so doc keeps every
		// record for the next xref.
		c := *doc
		c.Records = slices.Clone(doc.Records)
		c.XRefMap = maps.Clone(doc.XRefMap)
		refs, err := c.RemoveRecord(xref)
		if err != nil {
			return nil, err
		}
		// The library indexes another record with the same xref in its
		// place, whose pointers would be missed.
		if c.GetRecord(xref) != nil {
			return nil, fmt.Errorf("%s defines %s more than once", inputName(in), xref)
		}
		for _, ref := range refs {
			pointers = append(pointers, pointer{From: optString(ref.XRef), Path: strings.Join(ref.Path, "."), To: xref})
		}
	}
	return pointers, nil
}

// writeRefsText writes one pointer per line.
func writeRefsText(w io.Writer, pointers []pointer) error {
	var b strings.Builder
	for _, p := range pointers {
		fmt.Fprintln(&b, p.line())
	}
	_, err := io.WriteString(w, b.String())
	return err
}
