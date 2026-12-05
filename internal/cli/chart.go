package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func newChartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "chart",
		Short: "Write a chart of a file's people: a Graphviz DOT graph or an SVG",
		Long: `Write a chart of a file's people, on stdout or to -o. A graph of the whole
tree is written as Graphviz DOT, for Graphviz to render: pipe it to
'dot -Tsvg' or 'dot -Tpdf'. A chart of one person's ancestors or descendants
is laid out by the CLI and written as SVG. To chart a branch, cut it first with
'gedcom extract'.

  tree         the whole file as DOT, one row per generation
  pedigree     a person's ancestors as an SVG box chart
  fan          a person's ancestors as an SVG fan chart
  descendants  a person's descendants as an SVG drop-line chart`,
		Example: `  gedcom chart tree family.ged --home @I1@ | dot -Tsvg -o tree.svg
  gedcom chart pedigree family.ged @I1@ -o chart.svg
  gedcom chart fan family.ged @I1@ -o fan.svg
  gedcom chart descendants family.ged @I1@ -o desc.svg`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown chart command %q; see 'gedcom chart --help'", args[0])}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newChartTreeCmd(), newChartPedigreeCmd(), newChartFanCmd(), newChartDescendantsCmd())
	return cmd
}

// addChartOutputFlag adds -o to a chart command. Unlike a write command's, it
// is optional: a chart goes to stdout by default.
func addChartOutputFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("output", "o", "", `file to write the chart to, or "-" for stdout (the default)`)
}

// writeChart writes a chart to -o, which may not name the input file in, or
// to stdout when -o is not given.
func writeChart(cmd *cobra.Command, in string, write func(io.Writer) error) error {
	out, err := cmd.Flags().GetString("output")
	if err != nil {
		return err
	}
	if out != "" {
		if out, err = outputPath(cmd, in); err != nil {
			return err
		}
	}
	if out == "" || out == stdio {
		return write(cmd.OutOrStdout())
	}
	return writeFileAtomic(filepath.Clean(out), write)
}

// dotEscaper escapes text for a quoted DOT string.
var dotEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// dotString is lines as one quoted DOT string, a label of one line each. A
// control character in a line is written as a space.
func dotString(lines ...string) string {
	for n, line := range lines {
		lines[n] = dotEscaper.Replace(oneLine(line))
	}
	return `"` + strings.Join(lines, `\n`) + `"`
}
