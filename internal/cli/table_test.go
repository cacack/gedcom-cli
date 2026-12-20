package cli

import (
	"testing"
)

// TestTableComments checks the rule both table formats share (README
// "Conventions"): a blank line, one of whitespace only and one starting with
// # are skipped, in a <table.tsv> before its header row too, and a row's CR
// is dropped.
func TestTableComments(t *testing.T) {
	skipped := "# a comment\n\n \t\n"
	t.Run("--batch", func(t *testing.T) {
		rows, err := readBatch(writeTemp(t, "batch.tsv", skipped+"@I1@\ta.jpg\r\n# @I2@\tb.jpg\n@I3@\tc.jpg\n"), 2, 2, "xref and path")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || rows[0].line != 4 || rows[0].fields[1] != "a.jpg" || rows[1].line != 6 {
			t.Errorf("rows = %+v", rows)
		}
	})
	t.Run("add-event", func(t *testing.T) {
		rows, err := readEventTable(writeTemp(t, "events.tsv", skipped+addEventTable+"@F1@\tMARR\t1901\t\t\n# @F2@\tMARR\t1902\t\t\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].xref != "@F1@" || rows[0].line != 5 {
			t.Errorf("rows = %+v", rows)
		}
	})
	t.Run("move-value", func(t *testing.T) {
		rows, err := readMoveTable(writeTemp(t, "moves.tsv", skipped+"path\tvalue\taction\nINDI.BIRT.ADDR\tA\tto PLAC\n# INDI.BIRT.ADDR\tB\tto PLAC\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].value != "A" || rows[0].line != 5 {
			t.Errorf("rows = %+v", rows)
		}
	})
	t.Run("places apply", func(t *testing.T) {
		table, err := readPlaceTable(writeTemp(t, "places.tsv", skipped+"place\tstandard\nA\tB\r\n# C\tD\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(table.places) != 1 || table.places[0] != "A" || table.rows["A"].standard != "B" {
			t.Errorf("table = %+v", table)
		}
	})

	// A <table.tsv> of comments only is a table with no rows, as a --batch
	// file of comments only is.
	for name, read := range map[string]func(string) error{
		"add-event":    func(p string) error { _, err := readEventTable(p); return err },
		"move-value":   func(p string) error { _, err := readMoveTable(p); return err },
		"places apply": func(p string) error { _, err := readPlaceTable(p); return err },
	} {
		if err := read(writeTemp(t, "none.tsv", skipped)); err != nil {
			t.Errorf("%s: err = %v, want none", name, err)
		}
	}
}
