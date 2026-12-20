package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cacack/gedcom-go/v3/encoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// mediaTitleRow is one requested edit: the TITL of an OBJE record's FILE.
type mediaTitleRow struct {
	line   int // in --batch, 0 for the positional form
	object string
	title  string
	file   string // the FILE to title, when the record has more than one
}

// mediaTitleResult is what media title did for one row.
type mediaTitleResult struct {
	Object string `json:"object"`
	File   string `json:"media_file"`
	Title  string `json:"title"`
	Action string `json:"action"`
}

// mediaTitleReport is what media title prints: the file written, and what it
// did for each row, in row order.
type mediaTitleReport struct {
	writeReport
	Objects []mediaTitleResult `json:"objects"`
	// Refused is each row refused, which stopped the write.
	Refused []mediaRefusal `json:"refused"`
}

func newMediaTitleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "title <file> (<xref> <title> [--file <path>] | --batch <tsv>) -o <out>",
		Short: "Set the TITL of an existing OBJE record, writing a new file",
		Long: `Set the title (TITL) of an OBJE record that already exists, such as one an
import left titled with a scan number or a file name, and write the result to
--output, or to stdout with -o - (the report then goes to stderr). The input
file is never changed. The record keeps its xref, its other lines and every
link to it.

The title is written where the record already holds one, replacing it. A
record with no title gets one where the file's GEDCOM version puts it: under
the FILE (2 TITL) in 5.5.1 and 7.0, beside it (1 TITL) in 5.5.

A record with more than one FILE is refused unless --file names the one to
title, by its path as FILE holds it (\ and / read alike). Such a record's
title is that FILE's own: a record-level TITL is left as it is, and in 5.5,
where a new title would go beside the FILEs and title them all, it is refused.

A row refused stops the write, with exit code 1 and nothing written: the
report lists each refused row as xref, "refused" and why (JSON "refused",
each with row, the --batch line or null, xref and reason). A row that exits 3
comes first: refused rows are reported once no row does. The reasons:

  several-files           the record has several FILEs and none is named
  no-file                 the record has no FILE
  no-matching-file        no FILE of the record holds the path named
  several-matching-files  several FILEs hold the path named
  shared-title            a 5.5 record with several FILEs and no title on
                          the one named: a title beside them titles them all

--batch reads rows from a tab-separated file instead of <xref> and <title>:
xref, title and an optional FILE path. Blank lines and lines starting with #
are skipped. A record may appear in only one row. Every row is applied or
none is: any row that names an unknown or non-OBJE record, or a record named
twice, is reported, by line, the exit code is 3 and nothing is written.

Text output is one tab-separated line per row: xref, action, FILE, title. The
action is "set" (the record had no title), "replaced" (it had another) or
"unchanged" (it already had this one). --format json lists the same under
"objects", one object per row, with object, file, title and action.

Records not involved are written exactly as they were read.`,
		Example: `  gedcom media title family.ged @O1@ "Example portrait" -o out.ged
  gedcom media title family.ged @O2@ "Census, 1920" --file scans/census.jpg -o out.ged
  gedcom media title family.ged --batch titles.tsv -o out.ged`,
		Args: func(cmd *cobra.Command, args []string) error {
			if batch, _ := cmd.Flags().GetString("batch"); batch != "" {
				if len(args) != 1 {
					return argCountError(cmd, errors.New("--batch takes the titles from its file: give <file> alone, without <xref> or <title>"))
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
			batch, _ := flags.GetString("batch")
			file, _ := flags.GetString("file")

			out, err := outputPath(cmd, args[0])
			if err != nil {
				return err
			}
			var rows []mediaTitleRow
			switch {
			case batch != "" && file != "":
				return usageError{errors.New("--batch cannot be combined with --file; give the FILE as the third column")}
			case batch != "":
				if rows, err = readMediaTitleBatch(batch); err != nil {
					return err
				}
			case args[2] == "":
				return usageError{errors.New("give a title; an empty one is not written")}
			default:
				rows = []mediaTitleRow{{object: args[1], title: args[2], file: file}}
			}

			res, err := decodeForWrite(args[0])
			if err != nil {
				return err
			}
			doc := res.Document
			results, refused, err := titleMedia(doc, rows)
			if err != nil {
				return err
			}
			report := mediaTitleReport{writeReport: newWriteReport(args[0], out), Objects: results, Refused: refused}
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
				for _, r := range results {
					if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Object, r.Action, oneLine(r.File), oneLine(r.Title)); err != nil {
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
	cmd.Flags().String("file", "", "path of the FILE to title, for a record with more than one")
	cmd.Flags().String("batch", "", "tab-separated file of rows: xref, title, optional FILE path")
	return cmd
}

// readMediaTitleBatch reads the rows of a media title --batch file.
func readMediaTitleBatch(name string) ([]mediaTitleRow, error) {
	batch, err := readBatch(name, 2, 3, "xref, title and an optional FILE path")
	if err != nil {
		return nil, err
	}
	rows := make([]mediaTitleRow, 0, len(batch))
	for _, b := range batch {
		row := mediaTitleRow{line: b.line, object: b.fields[0], title: b.fields[1]}
		if len(b.fields) == 3 {
			row.file = b.fields[2]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// titleMedia checks every row, then applies them all to doc's typed entities.
// When any row fails, doc is left unchanged and every failure is returned;
// when rows are refused and none fails, doc is left unchanged and the
// refusals are returned.
func titleMedia(doc *gedcom.Document, rows []mediaTitleRow) ([]mediaTitleResult, []mediaRefusal, error) {
	type target struct {
		object *gedcom.MediaObject
		file   *gedcom.MediaFile
		action string
	}
	legacy := doc.Header != nil && doc.Header.Version == gedcom.Version55
	targets := make([]target, len(rows))
	seen := map[string]int{} // xref to the index of the row that titles it
	var errs []string
	refused := []mediaRefusal{}
	refuse := func(r mediaRefusal) {
		refused = append(refused, r)
		errs = append(errs, r.message)
	}
	for i, row := range rows {
		records, err := findRecords(doc, []string{row.object})
		if err != nil {
			errs = append(errs, rowError(row.line, "%v", err))
			continue
		}
		record := records[0]
		object, ok := record.GetMediaObject()
		if !ok {
			errs = append(errs, rowError(row.line, "%s is a %s record; want an OBJE record", record.XRef, record.Type))
			continue
		}
		if j, ok := seen[record.XRef]; ok {
			errs = append(errs, rowError(row.line, "%s is already titled by line %d", record.XRef, rows[j].line))
			continue
		}
		seen[record.XRef] = i
		file, reason, msg := pickMediaFile(object, row.file)
		if reason != "" {
			refuse(refuseRow(row.line, record.XRef, reason, "%s %s", record.XRef, msg))
			continue
		}
		if legacy && len(object.Files) > 1 && file.Title == "" {
			refuse(refuseRow(row.line, record.XRef, reasonSharedTitle, "%s has %d FILE lines; a GEDCOM 5.5 TITL beside them would title them all", record.XRef, len(object.Files)))
			continue
		}
		action := actionReplaced
		switch mediaTitle(object, file) {
		case "":
			action = actionSet
		case row.title:
			action = actionUnchanged
		}
		targets[i] = target{object: object, file: file, action: action}
	}
	if len(errs) > len(refused) {
		return nil, nil, errors.New(strings.Join(errs, "\n"))
	}
	if len(refused) > 0 {
		return []mediaTitleResult{}, refused, nil
	}

	results := make([]mediaTitleResult, 0, len(rows))
	for i, row := range rows {
		t := targets[i]
		if t.action != actionUnchanged {
			setMediaTitle(t.object, t.file, row.title, legacy)
		}
		results = append(results, mediaTitleResult{Object: t.object.XRef, File: t.file.FileRef, Title: row.title, Action: t.action})
	}
	return results, refused, nil
}

// pickMediaFile returns the FILE of object that path names, or its only FILE
// when path is empty; otherwise the reason it cannot tell, and a message
// saying why.
func pickMediaFile(object *gedcom.MediaObject, path string) (*gedcom.MediaFile, string, string) {
	if path == "" {
		if len(object.Files) != 1 || object.Files[0] == nil {
			reason := reasonSeveralFiles
			if len(object.Files) == 0 {
				reason = reasonNoFileLine
			}
			return nil, reason, fmt.Sprintf("has %d FILE lines; name one with --file or a third column", len(object.Files))
		}
		return object.Files[0], "", ""
	}
	var found []*gedcom.MediaFile
	for _, f := range object.Files {
		if f != nil && normalizeMediaPath(f.FileRef) == normalizeMediaPath(path) {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		return nil, reasonNoMatchingFile, fmt.Sprintf("has no FILE line naming %s", oneLine(path))
	case 1:
		return found[0], "", ""
	}
	return nil, reasonSeveralMatchingFiles, fmt.Sprintf("has %d FILE lines naming %s; want exactly one", len(found), oneLine(path))
}

// mediaTitle is the TITL of file in object: under FILE, or beside it in the
// GEDCOM 5.5 record layout. A record-level TITL counts only for a record's
// only FILE; with several, it is shared, not the title of any one.
func mediaTitle(object *gedcom.MediaObject, file *gedcom.MediaFile) string {
	if file.Title == "" && len(object.Files) == 1 {
		return object.Title
	}
	return file.Title
}

// setMediaTitle sets the TITL of file in object where mediaTitle reads it.
// With no title yet, it goes beside FILE when legacy (GEDCOM 5.5), else under
// it. A record-level TITL is written only for a record's only FILE.
func setMediaTitle(object *gedcom.MediaObject, file *gedcom.MediaFile, title string, legacy bool) {
	if file.Title == "" && len(object.Files) == 1 && (object.Title != "" || legacy) {
		object.Title = title
		return
	}
	file.Title = title
}
