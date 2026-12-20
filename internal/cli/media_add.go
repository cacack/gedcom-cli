package cli

import (
	"errors"
	"fmt"
	"mime"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/encoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// Actions media add reports for a row.
const (
	actionCreated   = "created"   // a new OBJE record, linked from the record
	actionLinked    = "linked"    // an existing OBJE record, newly linked
	actionUnchanged = "unchanged" // the record already linked the OBJE record
)

// mediaRow is one requested link: a file to attach to a record, or to one
// of its citations when source is set.
type mediaRow struct {
	line  int // in --batch, 0 for <xref> <path>
	to    string
	path  string
	title string
	form  string // the row's own FORM, "" for none
	// source, in and page name a citation: the cited source's xref, the
	// path of the structure holding it (see parseCitePath) and its PAGE,
	// "" for any.
	source string
	in     string
	page   string
}

// mediaAdded is what media add did for one row: the record linked from, the
// OBJE record and its FILE.
type mediaAdded struct {
	From   string `json:"from"`
	Object string `json:"object"`
	File   string `json:"media_file"`
	Action string `json:"action"`
	// Source and Citation are set for a citation, and "" (null in JSON)
	// otherwise: the cited source and the citation's path, each tag with
	// its position (INDI.BIRT:1.SOUR:2).
	Source   optString `json:"source"`
	Citation optString `json:"citation"`
}

// mediaAddReport is what media add prints: the file written, and what it did
// for each row, in row order.
type mediaAddReport struct {
	writeReport
	Objects []mediaAdded `json:"objects"`
	// Refused is each row refused, which stopped the write.
	Refused []mediaRefusal `json:"refused"`
}

func newMediaAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <file> (<xref> <path> [--source <xref> --in <path> [--page <text>]] | --batch <tsv>) -o <out>",
		Short: "Link a media file from an individual, family or source, or from a citation in a record, writing a new file",
		Long: `Attach a media file to an individual, family or source record, or to a
citation in a record, and write the result to --output, or to stdout with
-o - (the report then goes to stderr). The input file is never changed.

The file is linked through an OBJE record: the first one with a FILE of that
path is reused, otherwise a new one is created (FILE, with FORM and TITL
under it, as the encoder writes them for the file's version). A new record's
xref is @O<n>@ with n one more than the highest n of any @O<n>@ the file
defines or points at (@O1@ in a file with none), so an xref freed below the
highest one left, by a record deleted or merged away, is not given to a new
one. The record then gets an OBJE line pointing at it, unless it already has
one. Running the same command again changes nothing.

--source, with --in, links the file from a citation instead: the SOUR line
pointing at --source directly under the structure --in names, in the record
<xref> names. --in is a tag path as 'gedcom list <file> tags' prints it,
starting with the record's type, and a tag may carry its position among its
parent's lines with that tag, counted from 1 in file order: INDI.BIRT:2 is
the record's second BIRT, INDI.NAME any of its names, and INDI alone the
record level. --page picks the citation whose PAGE is exactly that text. The
OBJE line is written last under the SOUR line (3 OBJE @O1@ under
2 SOUR @S1@) and every other line is written as read. The target must be
exactly one citation: one that matches none, or more than one, is refused,
the record's citations of that source are named with their paths and PAGEs,
and nothing is written. A citation that already links the OBJE record is
reported as unchanged.

--form sets the FORM. Without it, the FORM is the file's extension for a 5.x
file (jpg, pdf) and its media type for a 7.0 file (image/jpeg).

With --root, the path must be relative, stay inside --root and name a file
there. The path is written as given, with \ turned into /.

--batch reads rows from a tab-separated file instead of <xref> and <path>:
xref, path, an optional title, an optional FORM (leave the title column
empty to give a FORM with no title), and, to name a citation, the source,
the --in path and an optional PAGE in columns five to seven. A row's FORM
is its own fourth column, else the one its extension gives; --form with
--batch only applies to rows that give no FORM and whose extension gives
none. Blank lines and lines starting with # are skipped. Every row is
applied or none is: any row that names an unknown record, a path outside
--root or a file whose FORM cannot be told is reported, by line, the exit
code is 3 and nothing is written.

A row naming a citation the record does not hold exactly once is refused,
with exit code 1 and nothing written: the report lists each refused row as
xref, "refused" and why (JSON "refused", each with row, the --batch line or
null, xref and reason "no-citation" or "several-citations"). A row that
exits 3 comes first: refused rows are reported once no row does.

Text output is one tab-separated line per row: xref, object, action, path,
and for a citation its path with every position (INDI.BIRT:1.SOUR:1).
The action is "created" (a new OBJE record), "linked" (an existing one, newly
linked) or "unchanged" (already linked). --format json lists the same under
"objects", one object per row, with from (the record linked from), object,
file, action, and source and citation (null for a link from the record
itself).

Records not involved are written exactly as they were read.`,
		Example: `  gedcom media add family.ged @I1@ photos/ada.jpg --title "Ada, 1920" -o out.ged
  gedcom media add family.ged @I1@ scans/birth.jpg --source @S1@ --in INDI.BIRT -o out.ged
  gedcom media add family.ged --root media --batch links.tsv -o out.ged`,
		Args: func(cmd *cobra.Command, args []string) error {
			if batch, _ := cmd.Flags().GetString("batch"); batch != "" {
				if len(args) != 1 {
					return argCountError(cmd, errors.New("--batch takes the links from its file: give <file> alone, without <xref> or <path>"))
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
			flags := cmd.Flags()
			title, _ := flags.GetString("title")
			form, _ := flags.GetString("form")
			batch, _ := flags.GetString("batch")
			root, _ := flags.GetString("root")
			source, _ := flags.GetString("source")
			in, _ := flags.GetString("in")
			page, _ := flags.GetString("page")

			out, err := outputPath(cmd, args[0])
			if err != nil {
				return err
			}
			var rows []mediaRow
			var fallback string // with --batch, --form only fills in rows with no FORM
			switch {
			case batch != "" && (title != "" || source != "" || in != "" || flags.Changed("page")):
				return usageError{errors.New("--batch cannot be combined with --title, --source, --in or --page")}
			case batch != "":
				if rows, err = readMediaBatch(batch); err != nil {
					return err
				}
				fallback = form
			case args[1] == "" || args[2] == "":
				return usageError{errors.New("give an xref and a path, or --batch")}
			case (source == "") != (in == ""):
				return usageError{errors.New("give --source and --in together, to name a citation")}
			case flags.Changed("page") && source == "":
				return usageError{errors.New("--page needs --source and --in")}
			default:
				if in != "" {
					if _, _, err := parseCitePath(in); err != nil {
						return usageError{err}
					}
				}
				rows = []mediaRow{{to: args[1], path: args[2], title: title, form: form, source: source, in: in, page: page}}
			}

			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			doc := res.Document
			added, refused, err := addMedia(doc, rows, fallback, root)
			if err != nil {
				return err
			}
			report := mediaAddReport{writeReport: newWriteReport(args[0], out), Objects: added, Refused: refused}
			if len(refused) == 0 {
				if err := encoder.SyncTags(doc); err != nil {
					return err
				}
				if err := writeOutput(cmd, out, doc); err != nil {
					return err
				}
				report.Written = true
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				err = writeJSON(w, report)
			} else {
				for _, a := range added {
					line := fmt.Sprintf("%s\t%s\t%s\t%s", a.From, a.Object, a.Action, oneLine(a.File))
					if a.Citation != "" {
						line += "\t" + string(a.Citation)
					}
					if _, err := fmt.Fprintln(w, line); err != nil {
						return err
					}
				}
				err = writeMediaRefusals(w, refused)
			}
			if err != nil || len(refused) == 0 {
				return err
			}
			return mediaRefused(refused, out)
		},
	}
	addOutputFlag(cmd)
	cmd.Flags().String("title", "", "title of a new OBJE record's file (TITL)")
	cmd.Flags().String("form", "", "FORM of a new OBJE record's file; default from the extension (with --batch, only for rows whose FORM cannot be told otherwise)")
	cmd.Flags().String("batch", "", "tab-separated file of rows: xref, path, optional title, optional FORM, then optional source, --in path and PAGE of a citation")
	cmd.Flags().String("source", "", "xref of the source a citation cites, to link the media from that citation (with --in)")
	cmd.Flags().String("in", "", "tag path of the structure holding the citation, as list tags prints it, each tag with an optional :position (INDI.BIRT:2; INDI for the record level)")
	cmd.Flags().String("page", "", "the citation's PAGE, to choose between citations of one source under one structure")
	cmd.Flags().String("root", "", "media folder each path must name a file in")
	return cmd
}

// readMediaBatch reads the rows of a --batch file.
func readMediaBatch(name string) ([]mediaRow, error) {
	batch, err := readBatch(name, 2, 7, "xref, path, an optional title, an optional FORM, and a citation's source, path and optional PAGE")
	if err != nil {
		return nil, err
	}
	rows := make([]mediaRow, 0, len(batch))
	for _, b := range batch {
		row := mediaRow{line: b.line, to: b.fields[0], path: b.fields[1]}
		if len(b.fields) >= 3 {
			row.title = b.fields[2]
		}
		if len(b.fields) >= 4 {
			row.form = b.fields[3]
		}
		if len(b.fields) >= 5 {
			row.source = b.fields[4]
		}
		if len(b.fields) >= 6 {
			row.in = b.fields[5]
		}
		if len(b.fields) == 7 {
			row.page = b.fields[6]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// rowError prefixes a row's error with its --batch line, when it has one.
func rowError(line int, format string, a ...any) string {
	msg := fmt.Sprintf(format, a...)
	if line > 0 {
		return fmt.Sprintf("line %d: %s", line, msg)
	}
	return msg
}

// addMedia checks every row, then applies them all to doc: a record's link to
// its typed entity, a citation's to the record's Tags. A row's FORM is its
// own, else its extension's, else fallback. When any row fails, doc is left
// unchanged and every failure is returned; when rows are refused and none
// fails, doc is left unchanged and the refusals are returned.
func addMedia(doc *gedcom.Document, rows []mediaRow, fallback, root string) ([]mediaAdded, []mediaRefusal, error) {
	type target struct {
		record   *gedcom.Record
		citation *citation // nil for a link from the record
		form     string
	}
	targets := make([]target, len(rows))
	var errs []string
	refused := []mediaRefusal{}
	for i, row := range rows {
		records, err := findRecords(doc, []string{row.to})
		if err != nil {
			errs = append(errs, rowError(row.line, "%v", err))
			continue
		}
		record := records[0]
		var cite *citation
		if row.source != "" || row.in != "" || row.page != "" {
			var reason string
			if cite, reason, err = findCitation(record, row); err != nil {
				if reason != "" {
					refused = append(refused, refuseRow(row.line, record.XRef, reason, "%v", err))
				}
				errs = append(errs, rowError(row.line, "%v", err))
				continue
			}
		} else if mediaLinks(record) == nil {
			errs = append(errs, rowError(row.line, "%s is a %s record; want an individual, family or source", record.XRef, record.Type))
			continue
		}
		if msg := checkMediaPath(row.path, root); msg != "" {
			errs = append(errs, rowError(row.line, "%s", msg))
			continue
		}
		rowForm := row.form
		if rowForm == "" {
			rowForm = defaultForm(doc, row.path)
		}
		if rowForm == "" {
			rowForm = fallback
		}
		if rowForm == "" {
			hint := "pass --form"
			if row.line > 0 { // only --batch rows have a line

				hint = "give it in the fourth column or pass --form"
			}
			errs = append(errs, rowError(row.line, "cannot tell the FORM of %s from its extension; %s", row.path, hint))
			continue
		}
		targets[i] = target{record: record, citation: cite, form: rowForm}
	}
	if len(errs) > len(refused) {
		return nil, nil, errors.New(strings.Join(errs, "\n"))
	}
	if len(refused) > 0 {
		return []mediaAdded{}, refused, nil
	}

	// Citations are linked in the records' Tags first, and the entities
	// rebuilt from them, so the record links added to the entities after
	// are not overwritten.
	lastObject := highestXRef(doc, pointedXRefs(doc), "O")
	added := make([]mediaAdded, len(rows))
	citedAny := false
	for i, row := range rows {
		t := targets[i]
		filePath := strings.ReplaceAll(row.path, `\`, "/")
		result := mediaAdded{From: t.record.XRef, File: filePath, Action: actionLinked}
		object := findMediaObject(doc, filePath)
		if object == nil {
			lastObject++
			object = &gedcom.MediaObject{
				XRef:  "@O" + strconv.Itoa(lastObject) + "@",
				Files: []*gedcom.MediaFile{{FileRef: filePath, Form: t.form, Title: row.title}},
			}
			if err := doc.AddRecord(&gedcom.Record{XRef: object.XRef, Type: gedcom.RecordTypeMedia, Entity: object}); err != nil {
				return nil, nil, err
			}
			result.Action = actionCreated
		}
		result.Object = object.XRef
		if t.citation != nil {
			result.Source, result.Citation = optString(t.citation.source), optString(t.citation.path)
			if t.citation.links(t.record, object.XRef) {
				result.Action = actionUnchanged
			} else {
				t.citation.link(t.record, object.XRef)
				citedAny = true
			}
		}
		added[i] = result
	}
	if citedAny {
		decoder.SyncEntities(doc)
	}
	for i, t := range targets {
		if t.citation != nil {
			continue
		}
		media := mediaLinks(t.record)
		if hasMediaLink(*media, added[i].Object) {
			added[i].Action = actionUnchanged
		} else {
			*media = append(*media, &gedcom.MediaLink{MediaXRef: added[i].Object})
		}
	}
	return added, refused, nil
}

// citeStep is one tag of a citation's path and its position among its
// parent's lines with that tag, from 1; 0 in an --in path matches any.
type citeStep struct {
	tag string
	n   int
}

// parseCitePath splits an --in path, such as INDI.BIRT:2, into the record
// type and the steps below it; INDI alone has none, the record level. Like
// retagPath and movePath, every tag must be a GEDCOM tag; unlike them, a tag
// may carry a :position.
func parseCitePath(in string) (string, []citeStep, error) {
	invalid := fmt.Errorf("invalid --in %q: want a tag path from the record type, each tag with an optional :position, such as INDI.BIRT:2 or INDI", in)
	parts := strings.Split(in, ".")
	if !tagPattern.MatchString(parts[0]) {
		return "", nil, invalid
	}
	steps := make([]citeStep, 0, len(parts)-1)
	for _, part := range parts[1:] {
		tag, pos, hasPos := strings.Cut(part, ":")
		step := citeStep{tag: tag}
		if hasPos {
			n, err := strconv.Atoi(pos)
			if err != nil || n < 1 {
				return "", nil, invalid
			}
			step.n = n
		}
		if !tagPattern.MatchString(tag) || isContinuation(tag) {
			return "", nil, invalid
		}
		steps = append(steps, step)
	}
	return parts[0], steps, nil
}

// citation is a SOUR line of a record pointing at source, with its path:
// the record type and every tag down to it with its position.
type citation struct {
	tag    *gedcom.Tag
	source string
	steps  []citeStep
	path   string
	page   string // its PAGE, "" for none
}

// describe names c for a refusal: its path and PAGE.
func (c citation) describe() string {
	if c.page == "" {
		return c.path
	}
	return fmt.Sprintf("%s (PAGE %s)", c.path, oneLine(c.page))
}

// at reports whether c stands directly under the structure steps name.
func (c citation) at(steps []citeStep) bool {
	if len(c.steps) != len(steps)+1 {
		return false
	}
	for i, s := range steps {
		if c.steps[i].tag != s.tag || (s.n != 0 && c.steps[i].n != s.n) {
			return false
		}
	}
	return true
}

// links reports whether c already has an OBJE line pointing at xref.
func (c *citation) links(record *gedcom.Record, xref string) bool {
	for _, sub := range record.Subtree(c.tag)[1:] {
		if sub != nil && sub.Level == c.tag.Level+1 && sub.Tag == "OBJE" && strings.TrimSpace(sub.Value) == xref {
			return true
		}
	}
	return false
}

// link adds an OBJE line pointing at xref as c's last subordinate.
func (c *citation) link(record *gedcom.Record, xref string) {
	end := slices.Index(record.Tags, c.tag) + len(record.Subtree(c.tag))
	record.Tags = slices.Insert(record.Tags, end, &gedcom.Tag{Level: c.tag.Level + 1, Tag: "OBJE", Value: xref})
}

// citationsOf returns every SOUR line of record pointing at source, in file
// order. A line's parent is the nearest earlier line at a shallower level,
// as gedcom-go's Record.FindAll reads nesting.
func citationsOf(record *gedcom.Record, source string) []*citation {
	type frame struct {
		level  int
		steps  []citeStep
		counts map[string]int
	}
	recordType := string(record.Type)
	stack := []frame{{counts: map[string]int{}}}
	var found []*citation
	for _, t := range record.Tags {
		if t == nil || t.Level < 1 {
			continue
		}
		for stack[len(stack)-1].level >= t.Level {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		parent.counts[t.Tag]++
		steps := append(slices.Clip(parent.steps), citeStep{tag: t.Tag, n: parent.counts[t.Tag]})
		stack = append(stack, frame{level: t.Level, steps: steps, counts: map[string]int{}})
		if t.Tag != "SOUR" || strings.TrimSpace(t.Value) != source {
			continue
		}
		path := recordType
		for _, s := range steps {
			path += fmt.Sprintf(".%s:%d", s.tag, s.n)
		}
		c := &citation{tag: t, source: source, steps: steps, path: path}
		for _, sub := range record.Subtree(t)[1:] {
			if sub != nil && sub.Level == t.Level+1 && sub.Tag == "PAGE" {
				c.page = record.FullValue(sub)
				break
			}
		}
		found = append(found, c)
	}
	return found
}

// findCitation returns the one citation of record that row names. When row
// names none or more than one, it returns the reason the row is refused and
// an error naming the record's citations of the source; when row is wrong,
// an error alone.
func findCitation(record *gedcom.Record, row mediaRow) (*citation, string, error) {
	if row.source == "" || row.in == "" {
		return nil, "", errors.New("a citation needs both a source and an --in path")
	}
	recordType, steps, err := parseCitePath(row.in)
	if err != nil {
		return nil, "", err
	}
	if recordType != string(record.Type) {
		return nil, "", fmt.Errorf("--in %s starts at %s, but %s is a %s record", row.in, recordType, record.XRef, record.Type)
	}
	source := "@" + strings.Trim(row.source, "@") + "@"
	all := citationsOf(record, source)
	var matched []*citation
	for _, c := range all {
		if c.at(steps) && (row.page == "" || c.page == row.page) {
			matched = append(matched, c)
		}
	}
	if len(matched) == 1 {
		return matched[0], "", nil
	}
	target := fmt.Sprintf("%s at %s", source, row.in)
	if row.page != "" {
		target += fmt.Sprintf(" with PAGE %s", oneLine(row.page))
	}
	if len(matched) > 1 {
		return nil, reasonSeveralCitations, fmt.Errorf("%s has %d citations of %s: %s; give the PAGE of one", record.XRef, len(matched), target, describeCitations(matched))
	}
	if len(all) == 0 {
		return nil, reasonNoCitation, fmt.Errorf("%s has no citation of %s, and none of %s anywhere", record.XRef, target, source)
	}
	return nil, reasonNoCitation, fmt.Errorf("%s has no citation of %s; its citations of %s: %s", record.XRef, target, source, describeCitations(all))
}

func describeCitations(cites []*citation) string {
	names := make([]string, len(cites))
	for i, c := range cites {
		names[i] = c.describe()
	}
	return strings.Join(names, "; ")
}

// mediaLinks returns the media links of an individual, family or source
// record, or nil for any other record.
func mediaLinks(record *gedcom.Record) *[]*gedcom.MediaLink {
	if indi, ok := record.GetIndividual(); ok {
		return &indi.Media
	}
	if fam, ok := record.GetFamily(); ok {
		return &fam.Media
	}
	if sour, ok := record.GetSource(); ok {
		return &sour.Media
	}
	return nil
}

// checkMediaPath returns why p cannot be added, or "" when it can. With a
// root, p must be relative, stay inside root and name a file there.
func checkMediaPath(p, root string) string {
	if strings.TrimSpace(p) == "" {
		return "empty path"
	}
	if root == "" {
		return ""
	}
	if urlRef.MatchString(p) || absoluteRef.MatchString(p) {
		return fmt.Sprintf("path %s is outside --root %s: want a path relative to it", p, root)
	}
	rel := normalizeMediaPath(p)
	if escapesRoot(rel) {
		return fmt.Sprintf("path %s is outside --root %s", p, root)
	}
	if statMediaFile(root, rel) == nil {
		return fmt.Sprintf("no file %s under --root %s", p, root)
	}
	return ""
}

// defaultForm is the FORM for a file at p when --form is not given: its media
// type for a 7.0 document, its lowercased extension otherwise.
func defaultForm(doc *gedcom.Document, p string) string {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(p, `\`, "/")))
	if ext == "" {
		return ""
	}
	if doc.Header != nil && doc.Header.Version == gedcom.Version70 {
		mediaType, _, _ := mime.ParseMediaType(mime.TypeByExtension(ext))
		return mediaType
	}
	return strings.TrimPrefix(ext, ".")
}

// findMediaObject returns the first OBJE record with a FILE of path p.
func findMediaObject(doc *gedcom.Document, p string) *gedcom.MediaObject {
	want := normalizeMediaPath(p)
	for _, object := range doc.MediaObjects() {
		for _, file := range object.Files {
			if file != nil && normalizeMediaPath(file.FileRef) == want {
				return object
			}
		}
	}
	return nil
}

func hasMediaLink(links []*gedcom.MediaLink, xref string) bool {
	for _, link := range links {
		if link != nil && link.MediaXRef == xref {
			return true
		}
	}
	return false
}

// pointedXRefs is the set of xrefs that doc's records point at, defined or not.
func pointedXRefs(doc *gedcom.Document) map[string]bool {
	var version gedcom.Version
	if doc.Header != nil {
		version = doc.Header.DeclaredVersion
	}
	pointed := map[string]bool{}
	for _, record := range doc.Records {
		gedcom.VisitForVersion(record, version, func(xref string) { pointed[xref] = true })
	}
	return pointed
}

// highestXRef returns the highest N of any @<prefix>N@ that doc defines or
// that is in pointed, or 0 if there is none. A new record numbered after it
// takes neither a dangling pointer's xref nor one freed below it.
func highestXRef(doc *gedcom.Document, pointed map[string]bool, prefix string) int {
	highest := 0
	count := func(xref string) {
		digits, ok := strings.CutPrefix(strings.Trim(xref, "@"), prefix)
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
			return
		}
		if n, err := strconv.Atoi(digits); err == nil && n > highest {
			highest = n
		}
	}
	for _, record := range doc.Records {
		count(record.XRef)
	}
	for xref := range pointed {
		count(xref)
	}
	return highest
}
