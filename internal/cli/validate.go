package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	gedcomgo "github.com/cacack/gedcom-go/v3"
	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/validator"
	"github.com/spf13/cobra"
)

// severities are the levels of a finding, most severe first. They are the
// library's own levels, lowercased.
var severities = []string{"error", "warning", "info"}

const (
	sourceDecode   = "decode"
	sourceValidate = "validate"
)

// finding is one decode diagnostic or validation issue, as the library
// reported it.
type finding struct {
	Source      string    `json:"source"`
	Severity    string    `json:"severity"`
	Code        string    `json:"code"`
	Message     string    `json:"message"`
	Line        optInt    `json:"line"`
	XRef        optString `json:"xref"`
	RelatedXRef optString `json:"related_xref"`
	Context     optString `json:"context"`
}

type severityCounts struct {
	Error   int `json:"error"`
	Warning int `json:"warning"`
	Info    int `json:"info"`
}

type validateReport struct {
	File string `json:"file"`
	// MinSeverity is the filter Counts and Findings were limited by.
	MinSeverity string         `json:"min_severity"`
	Counts      severityCounts `json:"counts"`
	Findings    []finding      `json:"findings"`
}

// allStyleChecks is the --style value that turns on every style check.
const allStyleChecks = "all"

func newValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:        "validate <file>",
		SuggestFor: []string{"check", "lint"},
		Short:      "Report what the decoder could not read cleanly and what validation finds",
		Long: `Report the problems in a file: the lines the decoder could not read cleanly
(source "decode") and the issues validation finds in the records (source
"validate"). Findings are grouped by severity, errors first.

--min-severity limits the findings shown and counted. The exit code does not
depend on it: 1 when the file has any error-severity finding, otherwise 0.
A file that could not be read at all exits 3, with nothing on stdout.

Each JSON finding has source, severity, code and message, then line, xref,
related_xref and context, each null when not known. xref is the record a validate finding is
about, or the record a decode finding's line is in, for 'gedcom get' and
'gedcom put'; a decode finding in the header or outside any record has none.
The text format starts each line with the xref and the line number.

Validation includes the library's grammar check, which holds every structure
against the specification's tables for the version the header declares: a
substructure where the version does not permit it (UNEXPECTED_SUBSTRUCTURE),
one that appears more often than allowed under its parent, such as a second
SEX on an individual (CARDINALITY_EXCEEDED), a required one that is missing,
and values outside an enumeration or datatype. Its findings are errors,
except a structure 7.0 deprecates (DEPRECATED_STRUCTURE), a warning.

In a 7.0 file, a DATE that is a date but is not written as the specification
writes it is reported, quoting the value as written and its written form:

  DATE_CASE          warning: a month, keyword, calendar or epoch not in
                     capitals, such as "7 Jun 1882" or "abt 1923" (7.0.18
                     sections 1.1, 1.3 and 2.4: a grammar rule)
  DATE_LEADING_ZERO  info: a day or year with a leading zero, such as
                     "07 JUN 1882" (section 2.2: leading zeros "should be
                     omitted")

Neither is an error, so a 7.0 file whose only findings are these exits 0.
A DATE that must be an exact date (under CHAN, CREA or HEAD) and is not in
capitals is also an INVALID_PAYLOAD error, which does set the exit code.
'gedcom rewrite-dates' writes such dates in their written form. A 5.5 or
5.5.1 file is not checked: 5.5.1 reads its dates in either case and permits
leading zeros. docs/spec-references.md quotes the passages.

Findings are the library's, as reported. The decoder and the validator both
report a duplicated xref, so DUPLICATE_XREF appears once per source. A family
link only one record claims (a FAMS, FAMC, HUSB, WIFE or CHIL the other
record does not point back to) is an UNRECIPROCATED_<tag> warning on the
individual, with the family as related xref. Duplicate detection
(POTENTIAL_DUPLICATE) is slow on large files and runs only with --min-severity
info.

With --redact-living, the whole file is still validated, but a finding about
a presumed-living person, or a line in their record, reads Living instead of
its message.

--style turns on the library's personal-name style checks: habits in an
individual's NAME that are valid GEDCOM but usually worth tidying. They are
style, not conformance: off unless asked for, and their findings never change
the exit code. Each is reported at most once per level-1 NAME line, on the
individual and that line. Give codes, comma-separated or repeated, or "all";
--skip-style leaves codes out of that. The checks:

` + styleChecksHelp(),
		Example: `  gedcom validate family.ged
  gedcom validate --min-severity error family.ged
  gedcom validate --style all --skip-style NAME_TEXT_AFTER_SURNAME family.ged
  gedcom validate --format json family.ged | jq '.findings[] | select(.code == "ORPHANED_FAMS")'`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			minSeverity, err := cmd.Flags().GetString("min-severity")
			if err != nil {
				return err
			}
			if !slices.Contains(severities, minSeverity) {
				return usageError{fmt.Errorf("invalid --min-severity %q: want one of %s", minSeverity, strings.Join(severities, ", "))}
			}
			living, err := readLivingOptions(cmd)
			if err != nil {
				return err
			}
			style, err := styleChecks(cmd)
			if err != nil {
				return err
			}
			all, err := findings(args[0], minSeverity == "info", style, living)
			if err != nil {
				return err
			}
			report := newValidateReport(args[0], all, minSeverity)
			if format == formatJSON {
				err = writeJSON(cmd.OutOrStdout(), report)
			} else {
				err = writeReportText(cmd.OutOrStdout(), report)
			}
			if err != nil {
				return err
			}
			// The exit code is decided on every finding, not on the filtered
			// ones, less the style findings, which never change it.
			if errs := countSeverities(slices.DeleteFunc(slices.Clone(all), func(f finding) bool {
				return f.Source == sourceValidate && slices.Contains(style, f.Code)
			})).Error; errs == 1 {
				return found(fmt.Errorf("1 error in %s", inputName(args[0])))
			} else if errs > 1 {
				return found(fmt.Errorf("%d errors in %s", errs, inputName(args[0])))
			}
			return nil
		},
	}
	cmd.Flags().String("min-severity", "warning", "least severe findings to report: error, warning or info")
	cmd.Flags().StringSlice("style", nil, `name style checks to run, by code, or "all"; comma-separated or repeated`)
	cmd.Flags().StringSlice("skip-style", nil, "with --style, name style checks to leave out, by code; comma-separated or repeated")
	return cmd
}

// styleChecksHelp lists the library's style checks for validate's help: one
// line each with its code, severity and description.
func styleChecksHelp() string {
	var b strings.Builder
	for _, check := range validator.AllStyleChecks() {
		fmt.Fprintf(&b, "  %-24s %s: %s\n", check.Code, strings.ToLower(check.Severity.String()), check.Description)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// styleChecks is the codes --style and --skip-style select, in the library's
// order, or nil when --style is not given. A code the library does not know
// is a usage error.
func styleChecks(cmd *cobra.Command) ([]string, error) {
	style, err := cmd.Flags().GetStringSlice("style")
	if err != nil {
		return nil, err
	}
	skip, err := cmd.Flags().GetStringSlice("skip-style")
	if err != nil {
		return nil, err
	}
	if len(skip) > 0 && len(style) == 0 {
		return nil, usageError{fmt.Errorf("--skip-style needs --style")}
	}
	var known []string
	for _, check := range validator.AllStyleChecks() {
		known = append(known, check.Code)
	}
	for _, code := range style {
		if code != allStyleChecks && !slices.Contains(known, code) {
			return nil, usageError{fmt.Errorf("unknown --style check %q: want %q or one of %s", code, allStyleChecks, strings.Join(known, ", "))}
		}
	}
	for _, code := range skip {
		if !slices.Contains(known, code) {
			return nil, usageError{fmt.Errorf("unknown --skip-style check %q: want one of %s", code, strings.Join(known, ", "))}
		}
	}
	var codes []string
	for _, code := range known {
		if (slices.Contains(style, allStyleChecks) || slices.Contains(style, code)) && !slices.Contains(skip, code) {
			codes = append(codes, code)
		}
	}
	return codes, nil
}

// findings decodes the file at path and validates it, returning the decode
// diagnostics followed by the validation issues, each in the library's order.
//
// Duplicate detection is the validator's costliest check and reports at info
// severity, so it runs only when withDuplicates is set. style lists the name
// style checks to run, by code.
//
// Validation sees the whole document. With --redact-living, the findings about
// a record that redaction hides keep their code, xrefs and line but not their
// message or context, which can quote a name, date or place.
func findings(path string, withDuplicates bool, style []string, living livingOptions) ([]finding, error) {
	res, err := decodeFileWithDiagnostics(path)
	if err != nil {
		return nil, err
	}
	// Strict makes the library return every severity: --min-severity filters
	// afterwards, and the exit code needs every error.
	issues := gedcomgo.ValidateAllWithOptions(res.Document, &validator.ValidateOptions{
		Strictness:             validator.StrictnessStrict,
		SkipDuplicateDetection: !withDuplicates,
		CheckGrammar:           true,
		StyleChecks:            style,
	})

	all := decodeFindings(res.Diagnostics)
	for _, i := range issues {
		all = append(all, validationFinding(i))
	}
	if living.redact {
		redactFindings(all, res.Document, hiddenRecords(res.Document, presumedLiving(res.Document, living.cfg)))
	}
	return all, nil
}

// validationFinding is a validation issue as a finding.
func validationFinding(i validator.Issue) finding {
	return finding{
		Source:      sourceValidate,
		Severity:    severityName(i.Severity),
		Code:        i.Code,
		Message:     i.Message,
		Line:        optInt(i.LineNumber),
		XRef:        optString(i.RecordXRef),
		RelatedXRef: optString(i.RelatedXRef),
	}
}

// decodeFindings is the decoder's diagnostics as findings, in its order.
func decodeFindings(diags decoder.Diagnostics) []finding {
	out := make([]finding, 0, len(diags))
	for _, d := range diags {
		out = append(out, finding{
			Source:   sourceDecode,
			Severity: severityName(d.Severity),
			Code:     d.Code,
			Message:  d.Message,
			Line:     optInt(d.Line),
			XRef:     optString(d.XRef),
			Context:  optString(d.Context),
		})
	}
	return out
}

// severityName is a library severity as one of severities. A level this
// command does not know is reported as an error, so that it is never filtered
// out, left uncounted or missing from the text report.
func severityName(severity fmt.Stringer) string {
	name := strings.ToLower(severity.String())
	if !slices.Contains(severities, name) {
		return "error"
	}
	return name
}

// newValidateReport keeps the findings at minSeverity or above and counts them.
func newValidateReport(path string, all []finding, minSeverity string) validateReport {
	shown := make([]finding, 0, len(all))
	for _, f := range all {
		if slices.Index(severities, f.Severity) <= slices.Index(severities, minSeverity) {
			shown = append(shown, f)
		}
	}
	return validateReport{File: inputName(path), MinSeverity: minSeverity, Counts: countSeverities(shown), Findings: shown}
}

func countSeverities(findings []finding) severityCounts {
	var counts severityCounts
	for _, f := range findings {
		switch f.Severity {
		case "error":
			counts.Error++
		case "warning":
			counts.Warning++
		case "info":
			counts.Info++
		}
	}
	return counts
}

func writeReportText(w io.Writer, report validateReport) error {
	if len(report.Findings) == 0 {
		_, err := fmt.Fprintf(w, "%s: no findings\n", report.File)
		return err
	}
	return writeFindingGroups(w, report.Counts, report.Findings)
}

// writeFindingGroups writes findings grouped by severity, most severe first:
// a heading with each group's count, then one indented line per finding.
func writeFindingGroups(w io.Writer, c severityCounts, findings []finding) error {
	counts := map[string]int{"error": c.Error, "warning": c.Warning, "info": c.Info}
	for _, severity := range severities {
		if counts[severity] == 0 {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s (%d)\n", severity, counts[severity]); err != nil {
			return err
		}
		for _, f := range findings {
			if f.Severity != severity {
				continue
			}
			if _, err := fmt.Fprintf(w, "  %s\n", findingLine(f)); err != nil {
				return err
			}
		}
	}
	return nil
}

// findingLine is one finding as text: where it is, its code, its message and
// its source, tab-separated.
func findingLine(f finding) string {
	var where []string
	if f.XRef != "" {
		where = append(where, string(f.XRef))
	}
	if f.Line > 0 {
		where = append(where, fmt.Sprintf("line %d", f.Line))
	}
	if len(where) == 0 {
		where = append(where, "-")
	}
	message := f.Message
	if f.RelatedXRef != "" {
		message += " (related: " + string(f.RelatedXRef) + ")"
	}
	if f.Context != "" {
		message += fmt.Sprintf(" (context: %q)", f.Context)
	}
	return strings.Join([]string{oneLine(strings.Join(where, " ")), oneLine(f.Code), oneLine(message), f.Source}, "\t")
}
