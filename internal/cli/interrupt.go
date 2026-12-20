package cli

import (
	"os"
	"os/signal"
	"syscall"
)

// removeOnInterrupt removes the temporary file f if the process is
// interrupted or terminated before the returned stop is called, then exits
// with the status a shell reports for that signal (130 for an interrupt). A
// signal would otherwise end the process before any deferred cleanup, leaving
// f, which may hold the whole unredacted tree, beside the output.
func removeOnInterrupt(f *os.File) (stop func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-signals:
			// Closed first: Windows does not remove an open file.
			_ = f.Close()
			_ = os.Remove(f.Name())
			status := 1
			if n, ok := sig.(syscall.Signal); ok {
				status = 128 + int(n)
			}
			os.Exit(status)
		case <-done:
		}
	}()
	return func() {
		signal.Stop(signals)
		close(done)
	}
}
