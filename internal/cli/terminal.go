package cli

import (
	"fmt"
	"io"
	"os"
)

// isTerminal reports whether w is a terminal: a character device, which also
// counts /dev/null, where escaping is harmless. A variable so that a test can
// stand in for a terminal.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// terminalSafe returns w, or when w is a terminal a writer that escapes the
// control characters written to it, and a flush to call once writing is done.
// A file from someone else can hold escape sequences in its values; raw, they
// would retitle the terminal or hide the lines that follow. Output that is
// piped or redirected is never changed, so 'get' still prints what 'put'
// takes back.
func terminalSafe(w io.Writer) (io.Writer, func()) {
	if !isTerminal(w) {
		return w, func() {}
	}
	t := &terminalWriter{w: w}
	return t, t.flush
}

// terminalWriter writes each control character but the newline and the tab
// as Go writes it in a quoted string (\x1b for an escape, \u009b for a C1
// control in UTF-8), as 'validate' prints a line it could not read. A
// carriage return is kept only before a newline.
type terminalWriter struct {
	w io.Writer
	// held is a '\r' or a 0xC2 kept back until the byte after it is seen,
	// which may come in the next Write; 0 for none.
	held byte
}

func (t *terminalWriter) Write(p []byte) (int, error) {
	out := make([]byte, 0, len(p)+8)
	for _, b := range p {
		held := t.held
		t.held = 0
		switch {
		case held == '\r' && b == '\n':
			out = append(out, '\r')
		case held == '\r':
			out = append(out, `\r`...)
		case held == 0xC2 && b >= 0x80 && b <= 0x9F:
			out = fmt.Appendf(out, `\u%04x`, b)
			continue
		case held == 0xC2:
			out = append(out, held)
		}
		switch {
		case b == '\r' || b == 0xC2:
			t.held = b
		case b == '\n' || b == '\t':
			out = append(out, b)
		case b < 0x20 || b == 0x7F:
			out = fmt.Appendf(out, `\x%02x`, b)
		default:
			out = append(out, b)
		}
	}
	if _, err := t.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// flush writes a byte held back at the end of the output.
func (t *terminalWriter) flush() {
	switch t.held {
	case '\r':
		_, _ = io.WriteString(t.w, `\r`)
	case 0xC2:
		_, _ = t.w.Write([]byte{t.held})
	}
	t.held = 0
}
