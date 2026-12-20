package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	gedcomgo "github.com/cacack/gedcom-go/v3"
	"github.com/cacack/gedcom-go/v3/converter"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/cacack/gedcom-go/v3/validator"
	"github.com/spf13/cobra"
)

// convertTargets are the versions convert writes. The output is always UTF-8,
// which GEDCOM 5.5 does not allow, so 5.5 is not a target.
var convertTargets = []string{string(gedcom.Version551), string(gedcom.Version70)}

// convertReport is the library's ConversionReport with lowercase keys, plus
// the files involved, whether the output was written, what the decoder could
// not read cleanly in the input, and what validation finds in the output.
type convertReport struct {
	writeReport
	SourceVersion   string           `json:"source_version"`
	TargetVersion   string           `json:"target_version"`
	Decode          []finding        `json:"decode"`
	DataLoss        []dataLossItem   `json:"data_loss"`
	Dropped         []conversionNote `json:"dropped"`
	Approximated    []conversionNote `json:"approximated"`
	Normalized      []conversionNote `json:"normalized"`
	Preserved       []conversionNote `json:"preserved"`
	Transformations []transformation `json:"transformations"`
	Counts          severityCounts   `json:"counts"`
	Findings        []finding        `json:"findings"`
}

// dataLossItem is a converter.DataLossItem: Reason is the library's text, and
// Records the xrefs of the records it touches.
type dataLossItem struct {
	Feature string   `json:"feature"`
	Reason  string   `json:"description"`
	Records []string `json:"xrefs"`
}

// conversionNote is a gedcom.ConversionNote: Path is where in the file it is,
// as the library words it ("Individual @I1@ > NO"), Reason the library's
// text, and Result "" (null in JSON) for a value dropped.
type conversionNote struct {
	Path     string    `json:"location"`
	Original string    `json:"original"`
	Result   optString `json:"result"`
	Reason   string    `json:"description"`
}

type transformation struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Count       int      `json:"count"`
	Details     []string `json:"details"`
}

func newConvertCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "convert <file> --to <version> -o <out>",
		Short: "Rewrite a file as another GEDCOM version (5.5.1 or 7.0), in UTF-8",
		Long: `Rewrite a file as GEDCOM 5.5.1 or 7.0 with gedcom-go's converter, writing
the result to a new file in UTF-8 whatever the input's encoding (ANSEL, ASCII,
UTF-16 or a code page). The input is never modified, and the output may not be
the input file. An existing output file is replaced, and only once the whole
result is ready: a failed conversion leaves it as it was.

Lines the conversion does not change keep their layout (indentation, line
terminators, blank lines), so converting a UTF-8 file to the version it already
has writes it back byte-identical.

With -o -, the result goes to stdout and the report to stderr.

The report starts with what the decoder could not read cleanly in
the input; a line it could not parse is copied to the output as it was. Then
comes the library's conversion report, most serious first:

  decode           decoder diagnostics: severity, code, line, message
  data loss        features the target version cannot hold, with the records
                   (JSON feature, description and xrefs)
  dropped          each value that was dropped: location, original, result,
                   description (JSON keys; the location and description
                   are gedcom-go's words)
  approximated     values mapped to a near but not exact equivalent
  normalized       values whose form changed but whose meaning did not
  preserved        vendor tags (_TAG) carried through unchanged
  transformations  each kind of change, with a count
  validation       what validation finds in the converted document, as
                   'gedcom validate' reports it (JSON "counts" and
                   "findings"): its errors and warnings

With --fail-on-loss, a conversion that would lose data writes no output file
and exits 1, with the report still printed.

With --redact-living, what the report says about a presumed-living person
reads Living: a decode or validation finding on a line of their record or
naming it, and a note or transformation detail naming it. The note that renames
their xref for 7.0 is kept, as an xref is not redacted. The file written is
not redacted.`,
		Example: `  gedcom convert legacy.ged --to 5.5.1 -o legacy-utf8.ged
  gedcom convert --fail-on-loss legacy.ged --to 7.0 -o legacy-v7.ged
  gedcom convert --format json legacy.ged --to 5.5.1 -o out.ged | jq .data_loss`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 2 {
				if slices.Contains(convertTargets, args[1]) {
					return argCountError(cmd, fmt.Errorf("convert takes one file: give the version as --to %s", args[1]))
				}
				return argCountError(cmd, fmt.Errorf("convert takes one file: give the output as -o %s and the version as --to", args[1]))
			}
			return exactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			to, _ := cmd.Flags().GetString("to")
			failOnLoss, _ := cmd.Flags().GetBool("fail-on-loss")
			if !slices.Contains(convertTargets, to) {
				return usageError{fmt.Errorf("invalid --to %q: want %s", to, strings.Join(convertTargets, " or "))}
			}
			out, err := outputPath(cmd, args[0])
			if err != nil {
				return err
			}

			report, convErr := convertFile(cmd, args[0], out, gedcom.Version(to), failOnLoss)
			if report == nil {
				return convErr
			}
			w := reportWriter(cmd, out)
			if format == formatJSON {
				err = writeJSON(w, report)
			} else {
				err = writeConvertText(w, report)
			}
			if err != nil {
				return err
			}
			return convErr
		},
	}
	cmd.Flags().String("to", "", "version to write: 5.5.1 or 7.0 (required)")
	addOutputFlag(cmd)
	cmd.Flags().Bool("fail-on-loss", false, "write nothing and exit 1 if the conversion would lose data")
	return cmd
}

// convertFile converts the file at in to version to and writes it to out. It
// returns the report whenever the conversion ran, with an error when data
// loss stopped it (failOnLoss) or the output could not be written.
func convertFile(cmd *cobra.Command, in, out string, to gedcom.Version, failOnLoss bool) (*convertReport, error) {
	living, err := readLivingOptions(cmd)
	if err != nil {
		return nil, err
	}
	res, err := decodeForWrite(in)
	if err != nil {
		return nil, err
	}
	decode := decodeFindings(res.Diagnostics)
	var hidden []string // the xrefs of the records --redact-living hides
	if living.redact {
		srcHidden := hiddenRecords(res.Document, presumedLiving(res.Document, living.cfg))
		redactFindings(decode, res.Document, srcHidden)
		hidden = xrefsOf(srcHidden)
	}
	opts := converter.DefaultOptions()
	opts.StrictDataLoss = failOnLoss
	// The converted document is validated below, for findings with their
	// severity and code; the library's own validation gives only text.
	opts.Validate = false
	converted, lib, err := converter.ConvertWithOptions(res.Document, to, opts)
	if lib == nil {
		return nil, fmt.Errorf("convert %s: %w", inputName(in), err)
	}
	report := newConvertReport(in, out, lib)
	report.Decode = decode
	if converted != nil {
		report.Findings = convertedFindings(converted)
	}
	if living.redact {
		redactConvertReport(report, hidden)
		if converted != nil {
			redactFindings(report.Findings, converted, hiddenRecords(converted, presumedLiving(converted, living.cfg)))
		}
	}
	report.Counts = countSeverities(report.Findings)
	if errors.Is(err, converter.ErrDataLoss) {
		return report, found(fmt.Errorf("conversion of %s to %s would lose data (%s); %s not written",
			in, to, plural(len(lib.DataLoss), "item", "items"), outputName(out)))
	}
	if err != nil {
		return nil, fmt.Errorf("convert %s: %w", inputName(in), err)
	}

	if err := writeOutput(cmd, out, converted); err != nil {
		return nil, err
	}
	report.Written = true
	return report, nil
}

func newConvertReport(in, out string, r *gedcom.ConversionReport) *convertReport {
	report := &convertReport{
		writeReport:     newWriteReport(in, out),
		SourceVersion:   string(r.SourceVersion),
		TargetVersion:   string(r.TargetVersion),
		DataLoss:        []dataLossItem{},
		Dropped:         notes(r.Dropped),
		Approximated:    notes(r.Approximated),
		Normalized:      notes(r.Normalized),
		Preserved:       notes(r.Preserved),
		Transformations: []transformation{},
		Findings:        []finding{},
	}
	for _, d := range r.DataLoss {
		report.DataLoss = append(report.DataLoss, dataLossItem{d.Feature, d.Reason, append([]string{}, d.AffectedRecords...)})
	}
	for _, t := range r.Transformations {
		report.Transformations = append(report.Transformations, transformation{t.Type, t.Description, t.Count, append([]string{}, t.Details...)})
	}
	return report
}

// convertedFindings is what validation finds in the converted document doc:
// the checks the library's converter runs on it, with its default strictness
// (errors and warnings), without duplicate detection.
func convertedFindings(doc *gedcom.Document) []finding {
	out := []finding{}
	for _, i := range gedcomgo.ValidateAllWithOptions(doc, &validator.ValidateOptions{SkipDuplicateDetection: true}) {
		out = append(out, validationFinding(i))
	}
	return out
}

// redactConvertReport hides what the report says about a record named by one
// of xrefs: a note's original, result and reason, and a transformation detail
// read Living. The library reports these as text, so an
// entry is matched by the xref it names. Conversion to 7.0 may rename a
// record, and its normalized note maps the xref to the new one: that note is
// kept, as an xref is not redacted, and the new xref is hidden too.
func redactConvertReport(r *convertReport, xrefs []string) {
	isRename := func(n conversionNote) bool {
		return slices.Contains(xrefs, n.Original) && strings.HasPrefix(string(n.Result), "@") && strings.HasSuffix(string(n.Result), "@")
	}
	for _, n := range r.Normalized {
		if isRename(n) {
			xrefs = append(xrefs, string(n.Result))
		}
	}
	names := func(s string) bool {
		return slices.ContainsFunc(xrefs, func(x string) bool { return strings.Contains(s, x) })
	}
	for _, ns := range [][]conversionNote{r.Dropped, r.Approximated, r.Normalized, r.Preserved} {
		for i, n := range ns {
			if !isRename(n) && (names(n.Path) || names(n.Original) || names(string(n.Result))) {
				ns[i].Original, ns[i].Result, ns[i].Reason = redactedValue, redactedValue, redactedValue
			}
		}
	}
	for _, t := range r.Transformations {
		for i, d := range t.Details {
			if names(d) {
				t.Details[i] = redactedValue
			}
		}
	}
}

// xrefsOf is the xrefs of records, leaving out any without one.
func xrefsOf(records map[*gedcom.Record]bool) []string {
	var xrefs []string
	for record := range records {
		if record.XRef != "" {
			xrefs = append(xrefs, record.XRef)
		}
	}
	return xrefs
}

func notes(in []gedcom.ConversionNote) []conversionNote {
	out := make([]conversionNote, len(in))
	for i, n := range in {
		out[i] = conversionNote{n.Path, n.Original, optString(n.Result), n.Reason}
	}
	return out
}

// writeConvertText writes a summary line, then each non-empty section of the
// report as a heading with a count and one tab-separated line per item.
func writeConvertText(w io.Writer, r *convertReport) error {
	status := "wrote " + outputName(r.Output)
	if !r.Written {
		status = outputName(r.Output) + " not written"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s -> %s, %s\n", r.Input, versionName(r.SourceVersion), r.TargetVersion, status)

	section := func(name string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s (%d)\n", name, len(lines))
		for _, line := range lines {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	noteLines := func(ns []conversionNote) []string {
		lines := make([]string, len(ns))
		for i, n := range ns {
			lines[i] = joinFields(n.Path, n.Original, string(n.Result), n.Reason)
		}
		return lines
	}

	var decode []string
	for _, f := range r.Decode {
		decode = append(decode, joinFields(f.Severity, f.Code, fmt.Sprintf("line %d", f.Line), f.Message))
	}
	section("decode", decode)
	var loss []string
	for _, d := range r.DataLoss {
		loss = append(loss, joinFields(d.Feature, d.Reason, strings.Join(d.Records, " ")))
	}
	section("data loss", loss)
	section("dropped", noteLines(r.Dropped))
	section("approximated", noteLines(r.Approximated))
	section("normalized", noteLines(r.Normalized))
	section("preserved", noteLines(r.Preserved))
	var changes []string
	for _, t := range r.Transformations {
		changes = append(changes, joinFields(t.Type, t.Description, fmt.Sprint(t.Count)))
	}
	section("transformations", changes)
	var issues []string
	for _, f := range r.Findings {
		issues = append(issues, f.Severity+"\t"+findingLine(f))
	}
	section("validation", issues)

	_, err := io.WriteString(w, b.String())
	return err
}

// joinFields is one report line: the fields, each on one line, tab-separated.
func joinFields(fields ...string) string {
	for i, f := range fields {
		fields[i] = oneLine(f)
	}
	return strings.Join(fields, "\t")
}

func versionName(v string) string {
	if v == "" {
		return "unknown version"
	}
	return v
}
