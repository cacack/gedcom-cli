package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// listTypes are the types list accepts, as the user writes them: the record
// types, names for the individuals' NAME lines, plac for the distinct places,
// tags for the tag paths and values for the distinct values of one tag path.
var listTypes = []string{"indi", "fam", "sour", "repo", "obje", "subm", "note", "snote", "names", "plac", "tags", "values"}

// recordTypes are the listTypes that list records. Each one's record type is
// the type in upper case (indi lists INDI records).
var recordTypes = []string{"indi", "fam", "sour", "repo", "obje", "subm", "note", "snote"}

// withSeparator joins, in text output, the values a record has at one --with
// path.
const withSeparator = " | "

// listOptions are list's flags beyond --format: limit for every type, vendor
// for tags, path, the tag path of values split at its dots, repeated for names,
// livingReason for indi, and with, the --with paths of the record types, as
// given.
type listOptions struct {
	limit        int
	vendor       bool
	path         []string
	repeated     bool
	livingReason bool
	with         []string
}

// row is one listed record, place, tag path or value. Its JSON form is the
// row struct itself; fields gives the same values, in the same order, for text
// output. placRow alone has JSON keys, its coordinates, that text output
// leaves out.
type row interface{ fields() []string }

type indiRow struct {
	XRef   string    `json:"xref"`
	Name   optString `json:"name"`
	Birth  optString `json:"birth"`
	Death  optString `json:"death"`
	Living bool      `json:"living"`
}

// indiReasonRow is an indiRow with, from --living-reason, the rule that
// decided living and the event it went by.
type indiReasonRow struct {
	indiRow
	LivingReason  string    `json:"living_reason"`
	LivingEvent   optString `json:"living_event"`
	LivingDate    optString `json:"living_date"`
	LivingEventOf optString `json:"living_event_of"`
}

type famRow struct {
	XRef       string    `json:"xref"`
	Husband    optString `json:"husband"`
	Wife       optString `json:"wife"`
	Marriage   optString `json:"marriage"`
	ChildCount int       `json:"child_count"`
}

type sourRow struct {
	XRef   string    `json:"xref"`
	Title  optString `json:"title"`
	Author optString `json:"author"`
}

type repoRow struct {
	XRef string    `json:"xref"`
	Name optString `json:"name"`
}

type objeRow struct {
	XRef   string    `json:"xref"`
	Title  optString `json:"title"`
	File   optString `json:"media_file"`
	Format optString `json:"format"`
}

type submRow struct {
	XRef string    `json:"xref"`
	Name optString `json:"name"`
}

// noteRow is a shared note record: a 5.x NOTE or a 7.0 SNOTE.
type noteRow struct {
	XRef string    `json:"xref"`
	Text optString `json:"text"`
}

// nameRow is one NAME line of an individual. Position counts the person's
// names from 1, in file order. The parts are the values of the lines under
// the NAME, as written. See names the person's first earlier name whose
// value gedcom.SamePersonalName makes equal to this one, or is nil.
type nameRow struct {
	XRef          string    `json:"xref"`
	Position      int       `json:"position"`
	Value         optString `json:"value"`
	Given         optString `json:"given"`
	Surname       optString `json:"surname"`
	Suffix        optString `json:"suffix"`
	Nickname      optString `json:"nickname"`
	Type          optString `json:"type"`
	CitationCount int       `json:"citation_count"`
	See           *nameRef  `json:"see"`
}

// nameRef names one of a person's names by its position.
type nameRef struct {
	Position int `json:"position"`
}

// placRow is one distinct PLAC value. The coordinates are those of the MAP
// under a use of it, as written in the file; they are in JSON only.
type placRow struct {
	Count     int       `json:"count"`
	Place     string    `json:"place"`
	Latitude  optString `json:"latitude"`
	Longitude optString `json:"longitude"`
}

// tagRow is one tag path, such as INDI.BIRT.DATE, with its number of lines.
type tagRow struct {
	Count int    `json:"count"`
	Path  string `json:"path"`
}

// valueRow is one distinct value of a tag path.
type valueRow struct {
	Count int    `json:"count"`
	Value string `json:"value"`
}

// listReport is list's JSON: the rows, in the order text output prints them.
type listReport struct {
	Items []row `json:"items"`
}

// withRow is a record's row with, after its own fields, the record's values at
// each --with path: every line at the path, in file order, its CONT and CONC
// lines folded in. Its JSON form is the row's with a "with" key, an object
// from each path to its values.
type withRow struct {
	row
	paths  []string
	values [][]string
}

func (r withRow) fields() []string {
	fields := r.row.fields()
	for _, values := range r.values {
		fields = append(fields, strings.Join(values, withSeparator))
	}
	return fields
}

func (r withRow) MarshalJSON() ([]byte, error) {
	own, err := json.Marshal(r.row)
	if err != nil {
		return nil, err
	}
	with := make(map[string][]string, len(r.paths))
	for i, path := range r.paths {
		with[path] = r.values[i]
	}
	values, err := json.Marshal(with)
	if err != nil {
		return nil, err
	}
	// own is a JSON object with at least an xref: add the key before its }.
	return slices.Concat(own[:len(own)-1], []byte(`,"with":`), values, []byte("}")), nil
}

func (r indiRow) fields() []string {
	return []string{r.XRef, string(r.Name), string(r.Birth), string(r.Death), strconv.FormatBool(r.Living)}
}
func (r indiReasonRow) fields() []string {
	return append(r.indiRow.fields(), r.LivingReason, string(r.LivingEvent), string(r.LivingDate), string(r.LivingEventOf))
}
func (r famRow) fields() []string {
	return []string{r.XRef, string(r.Husband), string(r.Wife), string(r.Marriage), strconv.Itoa(r.ChildCount)}
}
func (r nameRow) fields() []string {
	see := ""
	if r.See != nil {
		see = strconv.Itoa(r.See.Position)
	}
	return []string{r.XRef, strconv.Itoa(r.Position), string(r.Value), string(r.Given), string(r.Surname), string(r.Suffix),
		string(r.Nickname), string(r.Type), strconv.Itoa(r.CitationCount), see}
}
func (r sourRow) fields() []string { return []string{r.XRef, string(r.Title), string(r.Author)} }
func (r repoRow) fields() []string { return []string{r.XRef, string(r.Name)} }
func (r objeRow) fields() []string {
	return []string{r.XRef, string(r.Title), string(r.File), string(r.Format)}
}
func (r submRow) fields() []string  { return []string{r.XRef, string(r.Name)} }
func (r noteRow) fields() []string  { return []string{r.XRef, string(r.Text)} }
func (r placRow) fields() []string  { return []string{strconv.Itoa(r.Count), r.Place} }
func (r tagRow) fields() []string   { return []string{strconv.Itoa(r.Count), r.Path} }
func (r valueRow) fields() []string { return []string{strconv.Itoa(r.Count), r.Value} }

func newListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:        "list <file> <type> [<path>]",
		SuggestFor: []string{"search", "find"},
		Short:      "List the records of one type, the names, places or tag paths, or a tag's values, one per line",
		Long: `List the records of one type, one per line, in file order; or, for names,
each NAME line of each individual, in file order; or, for plac, tags and
values, the distinct places, tag paths or values of one tag path in
the file, most used first.

Text output is tab-separated with no header. --format json lists the rows
under "items". The fields, which are also the JSON keys, are:

  indi   xref, name, birth, death, living (true or false)
  fam    xref, husband, wife, marriage, child_count
  sour   xref, title, author
  repo   xref, name
  obje   xref, title, file, format (of the record's first file)
  subm   xref, name
  note   xref, text (shared NOTE records, GEDCOM 5.x)
  snote  xref, text (shared SNOTE records, GEDCOM 7.0)
  names  xref, position, value, given, surname, suffix, nickname, type,
         citation_count, see
  plac   count, place (JSON adds latitude and longitude)
  tags   count, path
  values count, value (of the tag path given after it)

These cover every level-0 record type but SUBN (the GEDCOM 5.5 submission
record) and extension records (tags starting with _); 'gedcom get' prints
any record by xref.

Dates are printed as written in the file. An absent value is empty in text
and null in JSON. In text
output, control characters in a value (a line break in a multi-line title, a
tab) are printed as spaces; JSON keeps the value as it is.

--with adds a column for a tag path, as tags prints it, under the listed
record type (OBJE._OID for obje); it may be given more than once. The added
columns follow the type's own fields, in the order the paths are given. Each
holds the record's values at the path: the value of every line there, in file
order, with its CONT lines folded in as line breaks and its CONC lines
joined on. A record with no line at the path has an empty value. In text
output several values are joined by "` + withSeparator + `" and line breaks
are printed as spaces; in JSON a row has a "with" object from each path to
an array of its values, empty when there are none. --with applies to the record
types only, and a path under another record type, or a path given twice, is
an error. A record --redact-living hides has no values.

For obje, title and format are those of the first FILE. A record that puts
TITL and FORM beside FILE instead of under it (the GEDCOM 5.5 layout) lists
them empty; 'gedcom get' shows the whole record.

For names, each NAME line of an individual is a row, so a person with three
names has three rows, in file order. position is the name's place among the
person's names, from 1. value is the NAME value; given, surname, suffix,
nickname and type are the values of the GIVN, SURN, NSFX, NICK and TYPE
lines under it, as written, and empty when the line is absent (the first, if
repeated). citation_count is the number of SOUR lines under it. see is the
position of the person's first earlier name whose value equals this one's,
or empty when there is none (JSON {"position": N}, or null).
--repeated lists only the names with a see; on a file with none it
prints nothing. 'gedcom repeated-names' reports, and folds, the repeats whose
name pieces and TYPE agree too, and 'gedcom validate --style
NAME_PART_MISMATCH' reports a GIVN or SURN that disagrees with its value. A
person --redact-living hides has one name, Living.

` + samePersonalNameHelp + `

For plac, each distinct PLAC value in the file's records is listed once,
exactly as written, with how many times it is used: values that differ only
in spacing or case are separate rows, and an @@ in a 5.x file stays @@. A
PLAC line with no value, or only whitespace, is not listed. The order is
count, highest first, then place in byte order; --limit applies after
sorting. JSON adds latitude and longitude, as written, when a use of the
place has a MAP giving both: those of the first such use, so uses with
other coordinates are not shown. With --redact-living, uses in hidden
records are not counted, so a place used only there is left out.

For tags, each tag path in the file's records is listed once with how many
lines it has. A path is the record's type and the tags down to the line,
joined by dots (INDI.BIRT.DATE), and CONT and CONC lines have paths of their
own (INDI.NOTE.CONT). The counts add up to the file's lines less the header,
the trailer and each record's level-0 line; a line gedcom-go cannot read is
not counted either. --vendor lists only the paths with an extension tag (one
starting with _) in them, such as INDI._MILT and INDI._MILT.DATE.

For values, <path> names one path as tags prints it, below the record level
(INDI.SEX, not INDI), and each distinct value of a line at that path is
listed once, exactly as written, with how many lines have it. Tag names
compare exactly, case included. A value is its line's own: the CONT and CONC
lines that continue it are not part of it. A line with no value, or only
whitespace, is not listed.

tags and values sort and limit as plac does. With --redact-living, the lines
of hidden records are not counted, so a path or value found only there is
left out.

living is whether gedcom-go presumes the person living: no death, burial or
cremation, and no date of theirs, of a family they are a spouse in or of
their children, more than --living-years before --reference-year. A person
with no dates at all is presumed living.

--living-reason adds, for indi, four fields after living, before any --with
columns: living_reason, the rule gedcom-go decided by (death, old-event,
old-family-event, old-child-event, within-threshold or no-dates);
living_event, the tag of the event that decided; living_date, its DATE as
written; and living_event_of, the xref of the record it is on (the person
for death and old-event, the family for old-family-event, the child for
old-child-event). For death the event is the person's DEAT, or failing one
their BURI or CREM, so a person dead by burial or cremation only has
living_event BURI or CREM. The event fields are empty for within-threshold and
no-dates. With --redact-living, an event on a hidden record has no tag or
date.`,
		Example: `  gedcom list family.ged indi
  gedcom list --limit 20 family.ged fam
  gedcom list family.ged names
  gedcom list --repeated family.ged names
  gedcom list family.ged plac
  gedcom list --vendor family.ged tags
  gedcom list family.ged values INDI.EVEN.TYPE
  gedcom list --with OBJE.FILE.FORM._SIZE --with OBJE._OID family.ged obje
  gedcom list --format json family.ged indi | jq '.items[] | select(.name | test("/Example/"))'
  gedcom list --format json family.ged indi | jq '.items[] | select(.living | not)'
  gedcom list --living-reason --format json family.ged indi | jq '.items[] | select(.living_event == "BURI" or .living_event == "CREM")'`,
		Args: func(cmd *cobra.Command, args []string) error {
			switch len(args) {
			case 1:
				return argCountError(cmd, fmt.Errorf("list needs a type after the file: one of %s", strings.Join(listTypes, ", ")))
			case 3:
				return nil // the tag path of values; any other type refuses it below
			}
			return exactArgs(2)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			limit, err := cmd.Flags().GetInt("limit")
			if err != nil {
				return err
			}
			if limit < 0 {
				return usageError{fmt.Errorf("invalid --limit %d: want 0 (no limit) or more", limit)}
			}
			kind := strings.ToLower(args[1])
			if !slices.Contains(listTypes, kind) {
				return usageError{fmt.Errorf("unknown type %q: want one of %s", args[1], strings.Join(listTypes, ", "))}
			}
			opts := listOptions{limit: limit}
			if opts.vendor, err = cmd.Flags().GetBool("vendor"); err != nil {
				return err
			}
			if opts.vendor && kind != "tags" {
				return usageError{fmt.Errorf("--vendor applies only to tags, not %s", kind)}
			}
			if opts.repeated, err = cmd.Flags().GetBool("repeated"); err != nil {
				return err
			}
			if opts.repeated && kind != "names" {
				return usageError{fmt.Errorf("--repeated applies only to names, not %s", kind)}
			}
			if opts.livingReason, err = cmd.Flags().GetBool("living-reason"); err != nil {
				return err
			}
			if opts.livingReason && kind != "indi" {
				return usageError{fmt.Errorf("--living-reason applies only to indi, not %s", kind)}
			}
			tag := ""
			if len(args) == 3 {
				tag = args[2]
			}
			switch {
			case kind == "values" && tag == "":
				return usageError{fmt.Errorf("values needs a tag path after it, such as INDI.SEX")}
			case kind != "values" && len(args) == 3:
				return usageError{fmt.Errorf("a tag path is given only for values, not %s", kind)}
			case tag != "":
				opts.path = strings.Split(tag, ".")
				if len(opts.path) < 2 || slices.Contains(opts.path, "") {
					return usageError{fmt.Errorf("invalid tag path %q: want a record type and the tags below it, joined by dots, such as INDI.SEX", tag)}
				}
			}
			if opts.with, err = cmd.Flags().GetStringArray("with"); err != nil {
				return err
			}
			if len(opts.with) > 0 && !slices.Contains(recordTypes, kind) {
				return usageError{fmt.Errorf("--with applies only to the record types (%s), not %s", strings.Join(recordTypes, ", "), kind)}
			}
			for i, with := range opts.with {
				path := strings.Split(with, ".")
				if len(path) < 2 || slices.Contains(path, "") || path[0] != strings.ToUpper(kind) {
					return usageError{fmt.Errorf("invalid --with %q: want a tag path under %s, such as %[2]s.CHAN.DATE", with, strings.ToUpper(kind))}
				}
				// JSON keys the values by path, so a repeated path would be one
				// key there but two columns in text.
				if slices.Contains(opts.with[:i], with) {
					return usageError{fmt.Errorf("--with %q is given more than once", with)}
				}
			}
			doc, decisions, err := openDocumentDecisions(cmd, args[0])
			if err != nil {
				return err
			}
			rows := listRows(doc, decisions, kind, opts)
			if format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), listReport{Items: rows})
			}
			return writeRowsText(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().Int("limit", 0, "print at most this many rows; 0 means no limit")
	cmd.Flags().Bool("vendor", false, "for tags, list only the paths with an extension tag (starting with _)")
	cmd.Flags().Bool("repeated", false, "for names, list only the names equal to an earlier name of the same person")
	cmd.Flags().Bool("living-reason", false, "for indi, add the rule and the event that decided living: living_reason, living_event, living_date, living_event_of")
	cmd.Flags().StringArray("with", nil, "for a record type, add a column with each record's values at this tag path, such as OBJE._OID; repeatable")
	return cmd
}

// listRows builds the rows for kind, which must be one of listTypes.
// decisions are the individuals' living decisions.
func listRows(doc *gedcom.Document, decisions map[*gedcom.Individual]gedcom.LivingDecision, kind string, opts listOptions) []row {
	limit := opts.limit
	switch kind {
	case "indi":
		return recordRows(doc, (*gedcom.Record).GetIndividual, func(i *gedcom.Individual) row {
			d := decisions[i]
			r := indiRowOf(i, d.Living)
			if !opts.livingReason {
				return r
			}
			return indiReasonRow{indiRow: r, LivingReason: string(d.Reason), LivingEvent: optString(d.Tag), LivingDate: optString(d.Date), LivingEventOf: optString(d.XRef)}
		}, opts)
	case "fam":
		return recordRows(doc, (*gedcom.Record).GetFamily, newFamRow, opts)
	case "sour":
		return recordRows(doc, (*gedcom.Record).GetSource, newSourRow, opts)
	case "repo":
		return recordRows(doc, (*gedcom.Record).GetRepository, newRepoRow, opts)
	case "subm":
		return recordRows(doc, (*gedcom.Record).GetSubmitter, newSubmRow, opts)
	case "note":
		return recordRows(doc, (*gedcom.Record).GetNote, newNoteRow, opts)
	case "snote":
		return recordRows(doc, (*gedcom.Record).GetSharedNote, newSharedNoteRow, opts)
	case "obje":
		return recordRows(doc, (*gedcom.Record).GetMediaObject, newObjeRow, opts)
	case "names":
		return nameRows(doc, opts.repeated, limit)
	case "plac":
		return placeRows(doc, limit)
	case "tags":
		return tagRows(doc, opts.vendor, limit)
	default:
		return valueRows(doc, opts.path, limit)
	}
}

// recordRows maps the records of doc that get returns an entity for, in file
// order, to rows, and returns at most opts.limit of them; a limit of 0 means
// all of them. With opts.with, each row is a withRow.
func recordRows[T any](doc *gedcom.Document, get func(*gedcom.Record) (T, bool), toRow func(T) row, opts listOptions) []row {
	var records []*gedcom.Record
	for _, record := range doc.Records {
		if _, ok := get(record); ok {
			records = append(records, record)
		}
	}
	return rowsOf(records, opts.limit, func(record *gedcom.Record) row {
		entity, _ := get(record)
		r := toRow(entity)
		if len(opts.with) == 0 {
			return r
		}
		w := withRow{row: r, paths: opts.with}
		for _, with := range opts.with {
			values := []string{}
			for _, tag := range record.FindAll(strings.Split(with, ".")[1:]...) {
				values = append(values, record.FullValue(tag))
			}
			w.values = append(w.values, values)
		}
		return w
	})
}

// rowsOf maps at most limit entities to rows; a limit of 0 means all of them.
// The result is never nil, so that an empty list is [] in JSON.
func rowsOf[T any](entities []T, limit int, toRow func(T) row) []row {
	if limit > 0 && len(entities) > limit {
		entities = entities[:limit]
	}
	rows := make([]row, 0, len(entities))
	for _, entity := range entities {
		rows = append(rows, toRow(entity))
	}
	return rows
}

// nameRows lists each NAME line of each individual in doc, in file order, and
// returns at most limit of them; a limit of 0 means all of them. With
// repeated, only the names with a see are listed. The value and citations
// are gedcom-go's; the parts are read from the lines under the NAME, because
// the library fills a missing GIVN, SURN or NSFX from the value.
func nameRows(doc *gedcom.Document, repeated bool, limit int) []row {
	var rows []row
	for _, record := range doc.Records {
		ind, ok := record.GetIndividual()
		if !ok {
			continue
		}
		lines := record.FindAll("NAME")
		for i, name := range ind.Names {
			if name == nil {
				continue
			}
			r := nameRow{XRef: ind.XRef, Position: i + 1, Value: optString(name.Full), CitationCount: len(name.SourceCitations)}
			if k := slices.IndexFunc(ind.Names[:i], func(earlier *gedcom.PersonalName) bool {
				return earlier != nil && gedcom.SamePersonalName(earlier.Full, name.Full)
			}); k >= 0 {
				r.See = &nameRef{Position: k + 1}
			}
			if repeated && r.See == nil {
				continue
			}
			// A redacted record has no lines, so its name has no parts.
			if len(lines) == len(ind.Names) {
				r.Given, r.Surname, r.Suffix = namePart(record, lines[i], "GIVN"), namePart(record, lines[i], "SURN"), namePart(record, lines[i], "NSFX")
				r.Nickname, r.Type = namePart(record, lines[i], "NICK"), namePart(record, lines[i], "TYPE")
			}
			rows = append(rows, r)
		}
	}
	return rowsOf(rows, limit, func(r row) row { return r })
}

// namePart is the value of the first line tagged tag directly under name, a
// NAME line of record, or "" when it has none.
func namePart(record *gedcom.Record, name *gedcom.Tag, tag string) optString {
	for _, line := range record.Subtree(name) {
		if line != nil && line.Level == name.Level+1 && line.Tag == tag {
			return optString(line.Value)
		}
	}
	return ""
}

// placeRows counts the uses of each distinct PLAC value in doc's records and
// returns at most limit of them, most used first and then in byte order; a
// limit of 0 means all of them. gedcom-go has no call that enumerates places,
// so this walks the raw lines, as media check does for FILE.
func placeRows(doc *gedcom.Document, limit int) []row {
	counts := map[string]int{}
	coordinates := map[string]placRow{}
	for _, record := range doc.Records {
		for i, tag := range record.Tags {
			if tag == nil || tag.Tag != "PLAC" || strings.TrimSpace(tag.Value) == "" {
				continue
			}
			counts[tag.Value]++
			if _, ok := coordinates[tag.Value]; !ok {
				if latitude, longitude := placeCoordinates(record.Tags[i:]); latitude != "" && longitude != "" {
					coordinates[tag.Value] = placRow{Latitude: optString(latitude), Longitude: optString(longitude)}
				}
			}
		}
	}
	return countedRows(counts, limit, func(place string, count int) row {
		p := coordinates[place]
		p.Count, p.Place = count, place
		return p
	})
}

// placeCoordinates returns the LATI and LONG of the MAP under tags[0], a PLAC
// line followed by the rest of its record, or "" for each one absent.
func placeCoordinates(tags []*gedcom.Tag) (latitude, longitude string) {
	plac := tags[0].Level
	inMap := false
	for _, tag := range tags[1:] {
		if tag == nil {
			continue
		}
		if tag.Level <= plac {
			break
		}
		switch {
		case tag.Level == plac+1:
			inMap = tag.Tag == "MAP"
		case inMap && tag.Level == plac+2 && tag.Tag == "LATI" && latitude == "":
			latitude = tag.Value
		case inMap && tag.Level == plac+2 && tag.Tag == "LONG" && longitude == "":
			longitude = tag.Value
		}
	}
	return latitude, longitude
}

// tagRows counts the lines at each tag path in doc's records and returns at
// most limit of them, most used first and then in byte order; a limit of 0
// means all of them. With vendor, only paths holding an extension tag are
// counted. A line's path is its record's type, the tags of the lines it sits
// under (by Level) and its own tag. gedcom-go has no call that enumerates tag
// paths, so this walks the raw lines, as placeRows does.
func tagRows(doc *gedcom.Document, vendor bool, limit int) []row {
	counts := map[string]int{}
	for _, record := range doc.Records {
		path := []string{string(record.Type)}
		for _, tag := range record.Tags {
			if tag == nil {
				continue
			}
			path = append(path[:min(max(tag.Level, 1), len(path))], tag.Tag)
			if vendor && !slices.ContainsFunc(path, func(t string) bool { return strings.HasPrefix(t, "_") }) {
				continue
			}
			counts[strings.Join(path, ".")]++
		}
	}
	return countedRows(counts, limit, func(path string, count int) row { return tagRow{Count: count, Path: path} })
}

// valueRows counts the uses of each distinct value at path, a record type and
// the tags below it, in doc's records, and returns at most limit of them as
// tagRows does. A line with no value, or only whitespace, is not counted.
func valueRows(doc *gedcom.Document, path []string, limit int) []row {
	counts := map[string]int{}
	for _, record := range doc.Records {
		if string(record.Type) != path[0] {
			continue
		}
		for _, tag := range record.FindAll(path[1:]...) {
			if strings.TrimSpace(tag.Value) != "" {
				counts[tag.Value]++
			}
		}
	}
	return countedRows(counts, limit, func(value string, count int) row { return valueRow{Count: count, Value: value} })
}

// countedRows returns at most limit of counts as rows, count highest first and
// then key in byte order; a limit of 0 means all of them.
func countedRows(counts map[string]int, limit int, toRow func(key string, count int) row) []row {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return strings.Compare(a, b)
	})
	return rowsOf(keys, limit, func(key string) row { return toRow(key, counts[key]) })
}

// indiRowOf is an individual as list indi prints it; living is whether it is
// presumed living.
func indiRowOf(i *gedcom.Individual, living bool) indiRow {
	return indiRow{
		XRef:   i.XRef,
		Name:   optString(i.FullName()),
		Birth:  eventDate(i.BirthEvent()),
		Death:  eventDate(i.DeathEvent()),
		Living: living,
	}
}

func newFamRow(f *gedcom.Family) row {
	return famRow{
		XRef:       f.XRef,
		Husband:    optString(f.Husband),
		Wife:       optString(f.Wife),
		Marriage:   eventDate(f.MarriageEvent()),
		ChildCount: len(f.Children),
	}
}

func newSourRow(s *gedcom.Source) row {
	return sourRow{XRef: s.XRef, Title: optString(s.Title), Author: optString(s.Author)}
}

func newRepoRow(r *gedcom.Repository) row {
	return repoRow{XRef: r.XRef, Name: optString(r.Name)}
}

func newSubmRow(s *gedcom.Submitter) row {
	return submRow{XRef: s.XRef, Name: optString(s.Name)}
}

func newNoteRow(n *gedcom.Note) row {
	return noteRow{XRef: n.XRef, Text: optString(n.Text)}
}

func newSharedNoteRow(n *gedcom.SharedNote) row {
	return noteRow{XRef: n.XRef, Text: optString(n.Text)}
}

func newObjeRow(o *gedcom.MediaObject) row {
	r := objeRow{XRef: o.XRef}
	if len(o.Files) > 0 && o.Files[0] != nil {
		r.Title, r.File, r.Format = optString(o.Files[0].Title), optString(o.Files[0].FileRef), optString(o.Files[0].Form)
	}
	return r
}

// eventDate is the event's date as written in the file, or "" (null in JSON)
// when the record has no such event.
func eventDate(e *gedcom.Event) optString {
	if e == nil {
		return ""
	}
	return optString(e.Date)
}

// oneLine replaces each control character in a value with a space. It keeps a
// multi-line value, such as a source title with continuation lines, from
// breaking the one-record-per-line text format, and keeps escape sequences in
// a file from reaching the terminal.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func writeRowsText(w io.Writer, rows []row) error {
	for _, r := range rows {
		fields := r.fields()
		for i, field := range fields {
			fields[i] = oneLine(field)
		}
		if _, err := fmt.Fprintln(w, strings.Join(fields, "\t")); err != nil {
			return err
		}
	}
	return nil
}
