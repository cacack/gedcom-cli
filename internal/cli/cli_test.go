package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const sample = "testdata/minimal.ged"

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// oneReport reads the one report under key in stdout, a JSON report that
// lists one report per person or pair given, here one.
func oneReport[T any](t *testing.T, stdout, key string) T {
	t.Helper()
	var got []T
	if err := unmarshalKey([]byte(stdout), key, &got); err != nil {
		t.Fatalf("stdout has no list %q: %v\n%s", key, err, stdout)
	}
	if len(got) != 1 {
		t.Fatalf("stdout holds %d reports, want 1:\n%s", len(got), stdout)
	}
	return got[0]
}

func TestInfoText(t *testing.T) {
	code, stdout, stderr := run(t, "info", sample)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"Version:       5.5.1", "Source system: gedcom-cli-test", "Records:       4", "INDI  2", "FAM   1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestInfoJSON(t *testing.T) {
	code, stdout, stderr := run(t, "info", "--format", "json", sample)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got fileInfo
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if got.Version != "5.5.1" || got.Records != 4 || got.RecordTypes["INDI"] != 2 {
		t.Errorf("unexpected info: %+v", got)
	}
}

func TestVersionStampedByRelease(t *testing.T) {
	buildVersion = "v9.9.9"
	t.Cleanup(func() { buildVersion = "" })

	code, stdout, stderr := run(t, "--version")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "v9.9.9") {
		t.Errorf("stdout = %q, want the stamped version", stdout)
	}
}

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"--help"}, ExitOK},
		{"no args prints help", nil, ExitOK},
		{"version", []string{"--version"}, ExitOK},
		{"missing file", []string{"info", "testdata/does-not-exist.ged"}, ExitError},
		{"missing argument", []string{"info"}, ExitUsage},
		{"unknown flag", []string{"info", "--nope", sample}, ExitUsage},
		{"bad format", []string{"info", "--format", "xml", sample}, ExitUsage},
		{"unknown command", []string{"nope"}, ExitUsage},
		// The names before 1.0, kept as no aliases.
		{"merge-people", []string{"merge-people", sample, "I1", "I2", "-o", "-"}, ExitUsage},
		{"remove", []string{"remove", sample, "INDI.NOTE", "-o", "-"}, ExitUsage},
		{"name", []string{"name", sample, "I1", "1", "-o", "-"}, ExitUsage},
		{"unknown merge", []string{"merge", "persons", sample, "I1", "I2", "-o", "-"}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := run(t, tt.args...)
			if code != tt.want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.want, stderr)
			}
			if (code == ExitOK) != (stderr == "") {
				t.Errorf("exit %d with stderr %q: stderr must be set exactly on failure", code, stderr)
			}
		})
	}
}

// allCommands is every command under root, subcommands included. The tests of
// what every command must do walk it, so a new command cannot be left out.
func allCommands(root *cobra.Command) []*cobra.Command {
	var all []*cobra.Command
	for _, cmd := range root.Commands() {
		all = append(all, cmd)
		all = append(all, allCommands(cmd)...)
	}
	return all
}

// TestCommandsDocumented is the check for CONSTITUTION.md criterion C3.
// It covers the commands this repository defines, not Cobra's own help and
// completion commands: Cobra adds those when the command runs, so they are
// not in newRootCmd's tree, and their help is Cobra's to write.
func TestCommandsDocumented(t *testing.T) {
	for _, cmd := range allCommands(newRootCmd()) {
		if cmd.Short == "" {
			t.Errorf("command %q has no summary", cmd.CommandPath())
		}
		if cmd.Example == "" {
			t.Errorf("command %q has no example in its help", cmd.CommandPath())
		}
	}
}

// unmarshalKey decodes into v the value at key in data, a JSON report: the
// one list a test of that report reads.
func unmarshalKey(data []byte, key string, v any) error {
	var report map[string]json.RawMessage
	if err := json.Unmarshal(data, &report); err != nil {
		return err
	}
	raw, ok := report[key]
	if !ok {
		return fmt.Errorf("report has no %q", key)
	}
	return json.Unmarshal(raw, v)
}

// TestJSONKeysSnakeCase holds every json tag in this package to snake_case,
// the case of every command's JSON keys (CONTRIBUTING.md).
func TestJSONKeysSnakeCase(t *testing.T) {
	tag := regexp.MustCompile(`json:` + `"([^",]*)`) // split so this line has no tag
	snake := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			for _, m := range tag.FindAllStringSubmatch(line, -1) {
				if key := m[1]; key != "" && key != "-" && !snake.MatchString(key) {
					t.Errorf("%s:%d: json key %q is not snake_case", file, i+1, key)
				}
			}
		}
	}
}
