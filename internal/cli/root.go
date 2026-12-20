// Package cli implements the gedcom command. It holds no GEDCOM logic of its
// own: every command is a thin wrapper over github.com/cacack/gedcom-go.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/cacack/gedcom-go/v3/decoder"
	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// Exit codes. They are part of the command's contract with scripts and agents.
const (
	ExitOK    = 0 // the command succeeded
	ExitFound = 1 // the command ran and its report says no: validate found errors, an edit was refused and nothing written
	ExitUsage = 2 // the command line was wrong (unknown flag, missing argument)
	ExitError = 3 // the command could not run (unreadable file, decode error, no such record); stderr says why
)

const (
	formatText = "text"
	formatJSON = "json"
)

// usageError marks a mistake in how the command was invoked.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }

// foundError marks what a command found, as against a failure to run: the
// command read its input and wrote a report, and the report says no.
type foundError struct{ err error }

func (e foundError) Error() string { return e.err.Error() }
func (e foundError) Unwrap() error { return e.err }

// found marks err as the summary of a report the command wrote. Use it only
// where the report is written: ExitFound promises a caller one to read.
func found(err error) error { return foundError{err} }

// Run executes the gedcom command with args (without the program name) and
// returns the process exit code. Results go to stdout, diagnostics to stderr.
func Run(args []string, stdout, stderr io.Writer) int {
	return runWithStdin(args, nil, stdout, stderr)
}

// runWithStdin is Run reading stdin from stdin, or from os.Stdin when it is
// nil.
func runWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	stdout, flushStdout := terminalSafe(stdout)
	defer flushStdout()
	stderr, flushStderr := terminalSafe(stderr)
	defer flushStderr()

	if stdin == nil {
		stdin = os.Stdin
	}
	// Restored on return, so that no later run in this process reads a
	// stdin it was not given.
	defer func(prev io.Reader) { inputStdin = prev }(inputStdin)
	inputStdin = stdin
	root := newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	cmd, err := root.ExecuteC()
	if err == nil {
		return ExitOK
	}
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintf(stderr, "gedcom: %v\n", err)
		return ExitUsage
	}
	var fe foundError
	if errors.As(err, &fe) {
		// With -o -, a JSON report is on stderr, which then holds only
		// that JSON; the report says what the summary would.
		format, _ := cmd.Flags().GetString("format")
		output, _ := cmd.Flags().GetString("output")
		if format != formatJSON || output != stdio {
			fmt.Fprintf(stderr, "gedcom: %v\n", err)
		}
		return ExitFound
	}
	fmt.Fprintf(stderr, "gedcom: %v\n", err)
	return ExitError
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "gedcom",
		Short:         "Inspect, validate and correct GEDCOM genealogy files",
		Version:       version(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          noSubcommand,
		RunE:          func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
		// Cobra runs only the nearest PersistentPreRunE, so a subcommand
		// with its own would skip these checks: none may set one
		// (TestNoSubcommandPersistentPreRun).
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := redactLivingUsed(cmd); err != nil {
				return err
			}
			return stdinOnce(cmd, args)
		},
	}
	root.PersistentFlags().String("format", formatText, `output format: "text" or "json"`)
	addLivingFlags(root)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	// The root help lists the commands under these groups, in this order.
	groups := []struct {
		group    cobra.Group
		commands []*cobra.Command
	}{
		{cobra.Group{ID: "read", Title: "Read:"}, []*cobra.Command{newInfoCmd(), newListCmd(), newGetCmd(), newRefsCmd(), newRelativesCmd(), newAncestorsCmd(), newDescendantsCmd(), newChartCmd()}},
		{cobra.Group{ID: "check", Title: "Check:"}, []*cobra.Command{newValidateCmd(), newDuplicatesCmd(), newDiffCmd()}},
		{cobra.Group{ID: "edit", Title: "Edit records:"}, []*cobra.Command{newPutCmd(), newPutHeaderCmd(), newDeleteCmd(), newEditNameCmd(), newAddEventCmd(), newMediaCmd(), newPlacesCmd()}},
		{cobra.Group{ID: "bulk", Title: "Bulk edits by tag path:"}, []*cobra.Command{newStripCmd(), newRetagCmd(), newHoistCmd(), newMoveValueCmd(), newRewriteDatesCmd(), newFoldPublCmd(), newKeepLatestChanCmd()}},
		{cobra.Group{ID: "merge", Title: "Merge and fold:"}, []*cobra.Command{newMergeGroupCmd(), newRepeatedEventsCmd(), newRepeatedNamesCmd(), newFoldEventCmd()}},
		{cobra.Group{ID: "files", Title: "Files:"}, []*cobra.Command{newExtractCmd(), newCombineCmd(), newConvertCmd()}},
	}
	for _, g := range groups {
		root.AddGroup(&g.group)
		for _, cmd := range g.commands {
			cmd.GroupID = g.group.ID
			root.AddCommand(cmd)
		}
	}
	documentStdin(root)
	return root
}

// stdinArgs names, for each command that reads stdin, the arguments that
// read it when given as "-", as the command's Use names them: the GEDCOM
// file, and the xrefs, records or header some commands take: every list of
// xrefs reads "-" (TestXRefListsReadStdin). Any other
// argument given as "-", such as a <table.tsv>, or --batch, is a path.
// stdinOnce counts only these arguments, and stdinNote names them in the
// command's help.
var stdinArgs = map[string][]string{
	"info":               {"<file>"},
	"get":                {"<file>", "<xref>"},
	"refs":               {"<file>", "<xref>"},
	"list":               {"<file>"},
	"ancestors":          {"<file>"},
	"descendants":        {"<file>"},
	"relatives":          {"<file>", "<xref>"},
	"chart tree":         {"<file>"},
	"chart pedigree":     {"<file>"},
	"chart fan":          {"<file>"},
	"chart descendants":  {"<file>"},
	"media check":        {"<file>"},
	"media add":          {"<file>"},
	"media set":          {"<file>"},
	"media title":        {"<file>"},
	"places apply":       {"<file>"},
	"merge people":       {"<file>", "<drop>"},
	"merge families":     {"<file>", "<drop>"},
	"merge sources":      {"<file>", "<drop>"},
	"merge repositories": {"<file>", "<drop>"},
	"merge media":        {"<file>", "<drop>"},
	"repeated-events":    {"<file>", "<xref>"},
	"repeated-names":     {"<file>", "<xref>"},
	"fold-event":         {"<file>"},
	"fold-publ":          {"<file>", "<xref>"},
	"keep-latest-chan":   {"<file>", "<xref>"},
	"validate":           {"<file>"},
	"duplicates":         {"<file-a>", "<file-b>"},
	"extract":            {"<file>", "<xref>"},
	"put":                {"<file>", "<records.ged>"},
	"put-header":         {"<file>", "<header.ged>"},
	"delete":             {"<file>", "<xref>"},
	"edit-name":          {"<file>"},
	"retag":              {"<file>"},
	"strip":              {"<file>", "<xref>"},
	"hoist":              {"<file>", "<xref>"},
	"move-value":         {"<file>"},
	"add-event":          {"<file>"},
	"rewrite-dates":      {"<file>"},
	"convert":            {"<file>"},
	"diff":               {"<old>", "<new>"},
	"combine":            {"<file>"},
}

// commandName is cmd's path below the root command: "get", "chart tree".
func commandName(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
}

// stdinNote is what a command's help says of "-": which of its arguments
// read stdin, by stdinArgs.
func stdinNote(cmd *cobra.Command) string {
	return fmt.Sprintf(`Given as "-", %s is read from stdin; "-" may stand for one argument only.`, strings.Join(stdinArgs[commandName(cmd)], " or "))
}

// documentStdin adds stdinNote to the help of cmd and its subcommands that
// read stdin.
func documentStdin(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		documentStdin(sub)
	}
	if _, ok := stdinArgs[commandName(cmd)]; !ok {
		return
	}
	if cmd.Long == "" {
		cmd.Long = cmd.Short + "."
	}
	cmd.Long += "\n\n" + stdinNote(cmd)
}

// argNames are the names of cmd's positional arguments, as its Use gives
// them ("<file>", "<xref>"); the last is repeated when it ends in "...".
func argNames(cmd *cobra.Command) []string {
	var names []string
	for _, field := range strings.Fields(cmd.Use)[1:] {
		field = strings.Trim(field, "()[]")
		if !strings.HasPrefix(field, "<") {
			break
		}
		name, _, _ := strings.Cut(strings.TrimSuffix(strings.TrimSuffix(field, "..."), ">"), "|")
		names = append(names, name+">")
		if strings.HasSuffix(field, "...") {
			break
		}
	}
	return names
}

// stdinOnce is a usage error when "-" stands for more than one of the
// arguments of cmd that read stdin (stdinArgs): stdin can be read only once.
func stdinOnce(cmd *cobra.Command, args []string) error {
	// Cobra's hidden completion commands are given the command line being
	// completed, which is not run.
	if cmd.Name() == cobra.ShellCompRequestCmd || cmd.Name() == cobra.ShellCompNoDescRequestCmd {
		return nil
	}
	names, reads := argNames(cmd), stdinArgs[commandName(cmd)]
	var at []string
	for i, arg := range args {
		if arg != stdio || len(names) == 0 {
			continue
		}
		if name := names[min(i, len(names)-1)]; slices.Contains(reads, name) {
			at = append(at, name)
		}
	}
	if len(at) < 2 {
		return nil
	}
	if a, b := at[0], at[1]; a != b {
		return usageError{fmt.Errorf(`"-" may be given only once: it is given for both %s and %s`, a, b)}
	}
	return usageError{fmt.Errorf(`"-" may be given only once: it is given twice for %s`, at[0])}
}

// outputFormat reads and checks the --format flag.
func outputFormat(cmd *cobra.Command) (string, error) {
	format, err := cmd.Flags().GetString("format")
	if err != nil {
		return "", err
	}
	if format != formatText && format != formatJSON {
		return "", usageError{fmt.Errorf(`invalid --format %q: want "text" or "json"`, format)}
	}
	return format, nil
}

// noSubcommand is the Args of a command that only holds others (the root,
// chart, media, merge, places): an argument is a command it does not have,
// reported with Cobra's suggestions for it (Levenshtein distance, prefix and
// each command's SuggestFor).
func noSubcommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	kind := "command"
	if cmd.HasParent() {
		kind = cmd.Name() + " command"
	}
	msg := fmt.Sprintf("unknown %s %q", kind, args[0])
	// Cobra's default distance, which it sets only on the error it writes
	// itself.
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2
	}
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		quoted := make([]string, len(suggestions))
		for i, s := range suggestions {
			quoted[i] = strconv.Quote(s)
		}
		msg += fmt.Sprintf(" (did you mean %s?)", strings.Join(quoted, " or "))
	}
	return usageError{fmt.Errorf("%s; see '%s --help'", msg, cmd.CommandPath())}
}

// argCountError is the usage error for a wrong number of arguments to cmd:
// err, then cmd's usage line, which names the arguments it takes.
func argCountError(cmd *cobra.Command, err error) error {
	return usageError{fmt.Errorf("%w\nusage: %s", err, cmd.UseLine())}
}

// exactArgs is cobra.ExactArgs reporting an argCountError.
func exactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(n)(cmd, args); err != nil {
			return argCountError(cmd, err)
		}
		return nil
	}
}

// minArgs is cobra.MinimumNArgs reporting an argCountError.
func minArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.MinimumNArgs(n)(cmd, args); err != nil {
			return argCountError(cmd, err)
		}
		return nil
	}
}

// decodeFile reads and decodes the GEDCOM file at path.
func decodeFile(path string) (*gedcom.Document, error) {
	res, err := decodeFileWithDiagnostics(path)
	if err != nil {
		return nil, err
	}
	return res.Document, nil
}

// decodeFileWithDiagnostics is decodeFile keeping what the decoder could not
// read cleanly.
func decodeFileWithDiagnostics(path string) (*decoder.DecodeResult, error) {
	return decodeFileWithOptions(path, decoder.DefaultOptions())
}

// inputStdin is what an input file given as "-" reads: the stdin of the
// running command, set by runWithStdin. stdinOnce makes sure it is read once.
var inputStdin io.Reader = os.Stdin

// decodeFileWithOptions is decodeFileWithDiagnostics with the decoder's
// options given. Every command opens and decodes its input here; "-" reads
// it from stdin.
func decodeFileWithOptions(path string, opts *decoder.DecodeOptions) (*decoder.DecodeResult, error) {
	r := inputStdin
	if path != stdio {
		f, err := os.Open(filepath.Clean(path))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}

	res, err := decoder.DecodeWithDiagnostics(r, opts)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", inputName(path), err)
	}
	return res, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// optString is a string that is null in JSON when it is empty: a value the
// file does not have, or that does not apply. A report never gives "" for
// "none" (CONTRIBUTING.md, "JSON keys"); text output prints it empty.
type optString string

func (s optString) MarshalJSON() ([]byte, error) {
	if s == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(s))
}

// optInt is a line number or a position, counted from 1, that is null in JSON
// when it is 0: one that is not known or does not apply. A count is a plain
// int, whose 0 is a value.
type optInt int

func (n optInt) MarshalJSON() ([]byte, error) {
	if n == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(int(n))
}

// buildVersion is set by GoReleaser through -ldflags for release binaries.
var buildVersion string

// version reports the release version: stamped by GoReleaser for a downloaded
// binary, read from the module version for `go install`, or "dev".
func version() string {
	if buildVersion != "" {
		return buildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
