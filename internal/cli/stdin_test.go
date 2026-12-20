package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestStdinFile runs every command that takes a file with "-" for it and the
// file on stdin, and checks that it prints, and writes, what the same command
// prints and writes given the file's path, with the input named stdin. Its
// JSON report never names an input or output "-", with -o - as well. It
// fails for a command with no row.
func TestStdinFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.ged")
	empty := writeTemp(t, "empty.tsv", "")
	sources := livingWithSources(t)
	head := writeTemp(t, "head.ged", getRecord(t, sample, "HEAD"))
	cropFile, cropRoot := cropFixture(t, cropGED("3 TOP 10\n3 LEFT 10\n3 HEIGHT 100\n3 WIDTH 100\n"), 50, 50)
	// Each row reads sample from stdin, unless it names another file in; the
	// path run gives in's path for the "-".
	tests := map[string]struct {
		in   string
		args []string
	}{
		"info":               {"", []string{"info", "-"}},
		"get":                {"", []string{"get", "-", "@I1@"}},
		"refs":               {"", []string{"refs", "-", "@I1@"}},
		"list":               {"", []string{"list", "-", "indi"}},
		"ancestors":          {lineage, []string{"ancestors", "-", "@I1@"}},
		"descendants":        {lineage, []string{"descendants", "-", "@I8@"}},
		"relatives":          {"", []string{"relatives", "-", "@I1@"}},
		"chart tree":         {"", []string{"chart", "tree", "-"}},
		"chart pedigree":     {"", []string{"chart", "pedigree", "-", "@I1@"}},
		"chart fan":          {"", []string{"chart", "fan", "-", "@I1@"}},
		"chart descendants":  {"", []string{"chart", "descendants", "-", "@I1@"}},
		"media check":        {cropFile, []string{"media", "check", "--root", cropRoot, "-"}},
		"media add":          {"", []string{"media", "add", "-", "@I1@", "a.jpg", "-o", out}},
		"media set":          {"", []string{"media", "set", "-", "--batch", empty, "-o", out}},
		"media title":        {"", []string{"media", "title", "-", "--batch", empty, "-o", out}},
		"places apply":       {placesGED, []string{"places", "apply", "-", placesTable, "-o", out}},
		"merge people":       {"", []string{"merge", "people", "-", "@I1@", "@I2@", "-o", out}},
		"merge families":     {living, []string{"merge", "families", "-", "@F1@", "@F2@", "-o", out}},
		"merge sources":      {sources, []string{"merge", "sources", "-", "@S1@", "@S2@", "-o", out}},
		"merge repositories": {sources, []string{"merge", "repositories", "-", "@R1@", "@R2@", "-o", out}},
		"merge media":        {livingWithMedia(t, "1 OBJE @O2@\n"), []string{"merge", "media", "-", "@O1@", "@O2@", "-o", out}},
		"repeated-events":    {repeatedGED, []string{"repeated-events", "-"}},
		"repeated-names":     {repeatedNamesGED, []string{"repeated-names", "-"}},
		"fold-event":         {foldEventGED, []string{"fold-event", "-", "@I1@", "BIRT", "--keep", "2", "--drop", "1", "--note-prefix", "Also ", "-o", out}},
		"fold-publ":          {foldPublGED, []string{"fold-publ", "-", "-o", out}},
		"keep-latest-chan":   {keepLatestChanGED, []string{"keep-latest-chan", "-", "-o", out}},
		"validate":           {problems, []string{"validate", "-"}},
		"duplicates":         {duplicatesA, []string{"duplicates", "-", duplicatesB}},
		"extract":            {"", []string{"extract", "-", "@I1@", "-o", out}},
		"put":                {"", []string{"put", "-", writeTemp(t, "records.ged", getRecord(t, sample, "@I1@")), "-o", out}},
		"put-header":         {"", []string{"put-header", "-", head, "-o", out}},
		"delete":             {"", []string{"delete", "--force", "-", "@U1@", "-o", out}},
		"edit-name":          {"", []string{"edit-name", "-", "@I1@", "1", "--type", "birth", "-o", out}},
		"retag":              {retagGED, []string{"retag", "-", "INDI.BIRT.SOUR._APID", "EXID", "-o", out}},
		"strip":              {removeGED, []string{"strip", "-", "OBJE.FILE", "@O2@", "-o", out}},
		"hoist":              {hoistGED, []string{"hoist", "-", "INDI.BIRT.DATE", "-o", out}},
		"move-value":         {moveValueGED, []string{"move-value", "-", writeTemp(t, "moves.tsv", "path\tvalue\taction\tprefix\nINDI.BIRT.ADDR\tExample General Hospital\tprepend PLAC\t\n"), "-o", out}},
		"add-event":          {addEventGED, []string{"add-event", "-", writeTemp(t, "events.tsv", addEventTable+"@F12@\tMARR\t3 MAY 1901\t@S4@\tLedger, row 17\n"), "-o", out}},
		"rewrite-dates":      {rewriteDatesGED, []string{"rewrite-dates", "-", "-o", out}},
		"convert":            {"", []string{"convert", "-", "--to", "7.0", "-o", out}},
		"diff":               {diffNew, []string{"diff", diffOld, "-"}},
		"combine":            {"", []string{"combine", "--strategy", "zip", "-", "-o", out}},
	}
	for _, cmd := range allCommands(newRootCmd()) {
		if cmd.HasSubCommands() {
			continue
		}
		name := commandName(cmd)
		tt, ok := tests[name]
		if !ok {
			t.Errorf("command %q has no row: add one reading its file from stdin", name)
			continue
		}
		if !strings.Contains(cmd.Long, stdinNote(cmd)) {
			t.Errorf("command %q: its help does not say %q", name, stdinNote(cmd))
		}
		t.Run(name, func(t *testing.T) {
			if tt.in == "" {
				tt.in = sample
			}
			stdin := fileText(t, tt.in)
			fromPath := slices.Clone(tt.args)
			fromPath[slices.Index(fromPath, stdio)] = tt.in
			for _, format := range []string{formatText, formatJSON} {
				args := append([]string{"--format", format}, tt.args...)
				code, wantOut, wantErr := run(t, append([]string{"--format", format}, fromPath...)...)
				if code != ExitOK && code != ExitFound {
					t.Fatalf("%s, from the path: exit = %d, stderr = %q", format, code, wantErr)
				}
				wantFile := readOutput(t, out)
				gotCode, gotOut, gotErr := runStdin(t, stdin, args...)
				if gotCode != code {
					t.Fatalf("%s: exit = %d, want %d as from the path, stderr = %q", format, gotCode, code, gotErr)
				}
				if want := replacePath(wantOut, tt.in, "stdin"); gotOut != want {
					t.Errorf("%s: stdout =\n%s\nwant, as from the path,\n%s", format, gotOut, want)
				}
				if want := replacePath(wantErr, tt.in, "stdin"); gotErr != want {
					t.Errorf("%s: stderr = %q, want %q as from the path", format, gotErr, want)
				}
				if got := readOutput(t, out); got != wantFile {
					t.Errorf("%s: %s differs from the one written from the path:\n%s", format, out, got)
				}
				if format == formatJSON {
					noStdioName(t, gotOut)
				}
			}
			// With -o -, the GEDCOM is on stdout and the JSON report, which
			// names the output stdout, on stderr.
			if i := slices.Index(tt.args, out); i > 0 && tt.args[i-1] == "-o" {
				args := append([]string{"--format", "json"}, tt.args...)
				args[i+2] = stdio
				code, stdout, stderr := runStdin(t, stdin, args...)
				if code != ExitOK && code != ExitFound {
					t.Fatalf("-o -: exit = %d, stderr = %q", code, stderr)
				}
				if code == ExitOK && stdout == "" {
					t.Errorf("-o -: stdout is empty, want the GEDCOM")
				}
				noStdioName(t, stderr)
			}
		})
	}
}

// readOutput is the file at path, removed so the next run writes it anew;
// "" when there is none.
func readOutput(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// replacePath replaces path in s with name, as written raw and as escaped in
// a JSON string, where a Windows path's backslashes are doubled.
func replacePath(s, path, name string) string {
	escaped, err := json.Marshal(path)
	if err != nil {
		panic(err)
	}
	s = strings.ReplaceAll(s, string(escaped[1:len(escaped)-1]), name)
	return strings.ReplaceAll(s, path, name)
}

// noStdioName fails when report, a JSON report and any message after it,
// holds the string "-": an input or output read from stdin or written to
// stdout is named stdin or stdout.
func noStdioName(t *testing.T, report string) {
	t.Helper()
	var v any
	if err := json.NewDecoder(strings.NewReader(report)).Decode(&v); err != nil {
		t.Fatalf("not a JSON report: %v\n%s", err, report)
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			if v == stdio {
				t.Errorf("the JSON report holds %q:\n%s", stdio, report)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(v)
}

// TestStdinArgs checks stdinArgs against the commands: a row for every
// command that takes an argument, and for no other, naming only arguments
// the command's Use gives.
func TestStdinArgs(t *testing.T) {
	seen := map[string]bool{}
	for _, cmd := range allCommands(newRootCmd()) {
		name, args := commandName(cmd), argNames(cmd)
		reads, ok := stdinArgs[name]
		seen[name] = ok
		if !ok {
			if len(args) > 0 {
				t.Errorf("command %q takes %v but has no row in stdinArgs", name, args)
			}
			continue
		}
		for _, arg := range reads {
			if !slices.Contains(args, arg) {
				t.Errorf("stdinArgs[%q] names %s, not an argument of %q", name, arg, cmd.Use)
			}
		}
	}
	for name := range stdinArgs {
		if !seen[name] {
			t.Errorf("stdinArgs has a row for %q, which is not a command", name)
		}
	}
}

// TestStdinOnce checks that "-" for the file and for another argument is a
// usage error naming both, before stdin is read.
func TestStdinOnce(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"get", "-", "-"}, `"-" may be given only once: it is given for both <file> and <xref>`},
		{[]string{"extract", "-", "@I1@", "-", "-o", out}, `"-" may be given only once: it is given for both <file> and <xref>`},
		{[]string{"put", "-", "-", "-o", out}, `"-" may be given only once: it is given for both <file> and <records.ged>`},
		{[]string{"put-header", "-", "-", "-o", out}, `"-" may be given only once: it is given for both <file> and <header.ged>`},
		{[]string{"strip", "-", "INDI.NOTE", "-", "-o", out}, `"-" may be given only once: it is given for both <file> and <xref>`},
		{[]string{"diff", "-", "-"}, `"-" may be given only once: it is given for both <old> and <new>`},
		{[]string{"duplicates", "-", "-"}, `"-" may be given only once: it is given for both <file-a> and <file-b>`},
		{[]string{"combine", "--strategy", "zip", "-", "-", "-o", out}, `"-" may be given only once: it is given twice for <file>`},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			code, stdout, stderr := runStdin(t, fileText(t, sample), tt.args...)
			if code != ExitUsage {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, ExitUsage, stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr = %q, want %q", stderr, tt.want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
		})
	}
}

// TestStdinOnceOnlyStdinArgs checks that "-" counts toward the once rule
// only for an argument that reads stdin: a table given as "-" is a path, so
// it is not reported as stdin given twice.
func TestStdinOnceOnlyStdinArgs(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.ged")
	for _, args := range [][]string{
		{"places", "apply", "-", "-", "-o", out},
		{"move-value", "-", "-", "-o", out},
		{"add-event", "-", "-", "-o", out},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, _, stderr := runStdin(t, fileText(t, sample), args...)
			if code != ExitError || strings.Contains(stderr, "only once") || !strings.Contains(stderr, "-") {
				t.Errorf("exit = %d, stderr = %q, want %d opening the table \"-\" as a path", code, stderr, ExitError)
			}
		})
	}
}

// TestStdinOnceCompletion checks that shell completion of a command line
// giving "-" twice is not refused: Cobra's __complete command is given that
// line as its arguments, and does not run it.
func TestStdinOnceCompletion(t *testing.T) {
	for _, complete := range []string{cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd} {
		code, stdout, stderr := run(t, complete, "diff", "-", "-", "")
		if code != ExitOK || !strings.Contains(stdout, ":") {
			t.Errorf("%s: exit = %d, stdout = %q, stderr = %q", complete, code, stdout, stderr)
		}
	}
}

// TestInputStdinRestored checks that runWithStdin leaves inputStdin as it
// found it, so a later run in the process cannot read an earlier one's stdin.
func TestInputStdinRestored(t *testing.T) {
	before := inputStdin
	if code, _, stderr := runStdin(t, fileText(t, sample), "info", "-"); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if inputStdin != before {
		t.Errorf("inputStdin = %v after the run, want %v as before it", inputStdin, before)
	}
}

// TestNoSubcommandPersistentPreRun checks that only the root command has a
// persistent pre-run hook: Cobra runs only the nearest one, so a subcommand's
// own would skip the root's stdinOnce check.
func TestNoSubcommandPersistentPreRun(t *testing.T) {
	for _, cmd := range allCommands(newRootCmd()) {
		if cmd.PersistentPreRun != nil || cmd.PersistentPreRunE != nil {
			t.Errorf("command %q sets a persistent pre-run hook, which would skip the root's stdinOnce", commandName(cmd))
		}
	}
}

// TestStdinPipe chains two puts through a pipe: the file comes back
// byte-identical.
func TestStdinPipe(t *testing.T) {
	code, piped, stderr := run(t, "put", sample, os.DevNull, "-o", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	out := filepath.Join(t.TempDir(), "out.ged")
	code, _, stderr = runStdin(t, piped, "put", "-", os.DevNull, "-o", out)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if got, want := fileText(t, out), fileText(t, sample); got != want {
		t.Errorf("out.ged differs from %s:\n%s", sample, got)
	}
}

// TestXRefListsReadStdin checks that every list of xrefs a command's Use
// gives (<xref>..., <drop>...) shows "-" and reads stdin by stdinArgs, and
// that delete, given "-", deletes the records stdin names.
func TestXRefListsReadStdin(t *testing.T) {
	for _, cmd := range allCommands(newRootCmd()) {
		for _, field := range strings.Fields(cmd.Use)[1:] {
			field = strings.Trim(field, "()[]")
			if !strings.HasSuffix(field, "...") || !(strings.HasPrefix(field, "<xref") || strings.HasPrefix(field, "<drop")) {
				continue
			}
			name, _, _ := strings.Cut(field, "|")
			if !strings.HasSuffix(field, "|->...") || !slices.Contains(stdinArgs[commandName(cmd)], name+">") {
				t.Errorf("%q: %s does not read \"-\"", cmd.CommandPath(), field)
			}
		}
	}

	dir := t.TempDir()
	want, got := filepath.Join(dir, "want.ged"), filepath.Join(dir, "got.ged")
	code, wantReport, stderr := run(t, "delete", "--force", sample, "@U1@", "-o", want)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	code, gotReport, stderr := runStdin(t, "U1\n", "delete", "--force", sample, "-", "-o", got)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if fileText(t, got) != fileText(t, want) || replacePath(gotReport, got, "OUT") != replacePath(wantReport, want, "OUT") {
		t.Errorf("delete with -:\n%s\nwant:\n%s", gotReport, wantReport)
	}
}
