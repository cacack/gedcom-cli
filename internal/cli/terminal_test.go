package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// escapesFile is a made-up file whose NAME holds what a hostile file would:
// an escape sequence that sets the window title, one that colors the text, and a
// C1 control. (A carriage return ends a line for the decoder, so no value
// holds one; TestTerminalWriter covers it.)
const escapesFile = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n" +
	"0 @I1@ INDI\n1 NAME Ann \x1b]0;title\x07\x1b[31m/Example/ \u009b2J\n0 TRLR\n"

// asTerminal makes every writer count as a terminal for the test.
func asTerminal(t *testing.T) {
	t.Helper()
	was := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { isTerminal = was })
}

func writeEscapesFile(t *testing.T) (path, changed string) {
	t.Helper()
	dir := t.TempDir()
	path, changed = filepath.Join(dir, "a.ged"), filepath.Join(dir, "b.ged")
	if err := os.WriteFile(path, []byte(escapesFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(changed, []byte(strings.Replace(escapesFile, "Ann", "Anna", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, changed
}

// The escaping is applied to everything a command writes, in Run, so no
// command can print a file's control characters to a terminal. get and diff
// print a file's lines as they are, so they stand for the rest.
func TestTerminalOutputEscapesControlCharacters(t *testing.T) {
	path, changed := writeEscapesFile(t)
	asTerminal(t)
	for name, args := range map[string][]string{
		"get":    {"get", path, "@I1@"},
		"diff":   {"diff", path, changed},
		"put -o": {"put", path, os.DevNull, "-o", "-"},
		"stderr": {"get", path, "@I\x1b[31m9@"},
	} {
		t.Run(name, func(t *testing.T) {
			_, stdout, stderr := run(t, args...)
			out := stdout + stderr
			if strings.ContainsAny(out, "\x1b\x07\u009b") {
				t.Errorf("a control character reached the terminal:\n%q", out)
			}
			if name != "stderr" && !strings.Contains(out, `\x1b]0;title\x07\x1b[31m/Example/ \u009b2J`) {
				t.Errorf("the value is not shown escaped:\n%q", out)
			}
		})
	}
}

func TestPipedOutputIsNotEscaped(t *testing.T) {
	path, _ := writeEscapesFile(t)
	code, stdout, stderr := run(t, "get", path, "@I1@")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "0 @I1@ INDI\n1 NAME Ann \x1b]0;title\x07\x1b[31m/Example/ \u009b2J\n"; stdout != want {
		t.Errorf("get wrote %q, want the lines as read: %q", stdout, want)
	}
}

func TestTerminalWriter(t *testing.T) {
	for _, tt := range []struct {
		name   string
		writes []string
		want   string
	}{
		{"plain text, tabs and newlines pass", []string{"a\tb\nc é ü\n"}, "a\tb\nc é ü\n"},
		{"CRLF passes", []string{"a\r\nb\r\n"}, "a\r\nb\r\n"},
		{"CRLF split across writes", []string{"a\r", "\nb"}, "a\r\nb"},
		{"a lone carriage return", []string{"a\rb"}, `a\rb`},
		{"a carriage return at the end", []string{"a\r"}, `a\r`},
		{"escape, bell, delete and NUL", []string{"\x1b[2J\x07\x7f\x00"}, `\x1b[2J\x07\x7f\x00`},
		{"a C1 control", []string{"a\u009bb"}, `a\u009bb`},
		{"a C1 control split across writes", []string{"a\xc2", "\x9bb"}, `a\u009bb`},
		{"a letter that starts with the same byte", []string{"\xc2", "\xa9 ©"}, "© ©"},
		{"that byte at the end", []string{"a\xc2"}, "a\xc2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got bytes.Buffer
			w := &terminalWriter{w: &got}
			for _, s := range tt.writes {
				if n, err := io.WriteString(w, s); n != len(s) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", s, n, err)
				}
			}
			w.flush()
			if got.String() != tt.want {
				t.Errorf("wrote %q, want %q", got.String(), tt.want)
			}
		})
	}
}
