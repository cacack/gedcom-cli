package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// benchFile writes a made-up file of n individuals and n families to dir and
// returns its path.
func benchFile(b *testing.B, dir string, n int) string {
	b.Helper()
	var buf bytes.Buffer
	buf.WriteString("0 HEAD\n1 SOUR bench\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&buf, "0 @I%d@ INDI\n1 NAME Given%d /Example%d/\n1 SEX M\n1 BIRT\n2 DATE %d\n2 PLAC Town%d, Example\n1 FAMS @F%d@\n", i, i, i%500, 1700+i%200, i%1000, i)
	}
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&buf, "0 @F%d@ FAM\n1 HUSB @I%d@\n", i, i)
	}
	buf.WriteString("0 TRLR\n")
	path := filepath.Join(dir, "bench.ged")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		b.Fatal(err)
	}
	return path
}

// BenchmarkWrite measures the write path against reading alone: put with no
// records to put decodes the file and writes it back, validate only reads it.
// Writing should cost about what reading does.
func BenchmarkWrite(b *testing.B) {
	dir := b.TempDir()
	in := benchFile(b, dir, 20000)
	empty := filepath.Join(dir, "empty.ged")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		b.Fatal(err)
	}
	for name, args := range map[string][]string{
		"put":      {"put", in, empty, "-o", filepath.Join(dir, "out.ged")},
		"validate": {"validate", in},
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if code := Run(args, io.Discard, io.Discard); code != ExitOK {
					b.Fatalf("exit = %d", code)
				}
			}
		})
	}
}
