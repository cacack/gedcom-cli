package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// interruptedWriteEnv names the output file for TestInterruptedWriteHelper,
// which is not a test of its own: TestInterruptedWrite runs it in a child
// process to have a write in progress to signal.
const interruptedWriteEnv = "GEDCOM_TEST_INTERRUPTED_WRITE"

func TestInterruptedWriteHelper(t *testing.T) {
	out := os.Getenv(interruptedWriteEnv)
	if out == "" {
		t.Skip("helper process for TestInterruptedWrite")
	}
	_ = writeFileAtomic(out, func(w io.Writer) error {
		if _, err := io.WriteString(w, "0 HEAD\n"); err != nil {
			return err
		}
		fmt.Println("writing")
		select {} // until the signal
	})
}

func TestInterruptedWrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot be sent an interrupt on Windows")
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out.ged")
			const existing = "0 HEAD\n0 TRLR\n"
			if err := os.WriteFile(out, []byte(existing), 0o644); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptedWriteHelper$")
			cmd.Env = append(os.Environ(), interruptedWriteEnv+"="+out)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "writing\n" {
				_ = cmd.Process.Kill()
				t.Fatalf("helper said %q, %v; want it writing", line, err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 2 {
				t.Fatalf("mid-write the folder holds %d files, want the output and its temporary file", len(entries))
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}

			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 128+int(sig) {
				t.Errorf("helper ended with %v, want exit status %d", err, 128+int(sig))
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "out.ged" {
				t.Errorf("the folder holds %v, want only out.ged", entries)
			}
			if got, _ := os.ReadFile(out); string(got) != existing {
				t.Errorf("the existing output was changed to %q", got)
			}
		})
	}
}
