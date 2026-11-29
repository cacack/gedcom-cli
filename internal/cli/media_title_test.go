package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mediaTitle70GED is a GEDCOM 7.0 file: @O1@ has a title under its FILE, @O2@
// none, and @O3@ two files.
const mediaTitle70GED = `0 HEAD
1 GEDC
2 VERS 7.0
0 @I1@ INDI
1 NAME Ada /Example/
1 OBJE @O1@
0 @O1@ OBJE
1 FILE photos/scan0001.jpg
2 FORM image/jpeg
2 TITL scan0001
1 NOTE Kept as it is.
0 @O2@ OBJE
1 FILE photos/scan0002.jpg
2 FORM image/jpeg
0 @O3@ OBJE
1 FILE photos/a.jpg
2 FORM image/jpeg
1 FILE photos/b.jpg
2 FORM image/jpeg
2 TITL b
0 TRLR
`

func TestMediaTitleReplace70(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "@O1@", "Example portrait", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "@O1@\treplaced\tphotos/scan0001.jpg\tExample portrait\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	got := readFile(t, out)
	want := replaceOnce(t, mediaTitle70GED, "2 TITL scan0001\n", "2 TITL Example portrait\n")
	if got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}

	// Again, on the output: nothing changes.
	again := filepath.Join(t.TempDir(), "again.ged")
	code, stdout, stderr = run(t, "media", "title", "--format", "json", out, "O1", "Example portrait", "-o", again)
	if code != ExitOK || stderr != "" {
		t.Fatalf("second run: exit = %d, stderr = %q", code, stderr)
	}
	var results []mediaTitleResult
	if err := json.Unmarshal([]byte(stdout), &results); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	wantResult := mediaTitleResult{Object: "@O1@", File: "photos/scan0001.jpg", Title: "Example portrait", Action: "unchanged"}
	if len(results) != 1 || results[0] != wantResult {
		t.Errorf("second run result = %+v", results)
	}
	if readFile(t, again) != got {
		t.Errorf("second run changed the file:\n%s", readFile(t, again))
	}
}

func TestMediaTitleSet70(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "@O2@", "Example portrait", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "@O2@\tset\tphotos/scan0002.jpg\tExample portrait\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	want := replaceOnce(t, mediaTitle70GED, "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n", "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n2 TITL Example portrait\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}

func TestMediaTitleSeveralFiles(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "@O3@", "Example portrait", "-o", out)
	if code != ExitError || stdout != "" {
		t.Fatalf("exit = %d, stdout = %q", code, stdout)
	}
	if want := "@O3@ has 2 FILE lines; name one with --file"; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output written: %v", err)
	}

	// Named, the file is titled.
	code, stdout, stderr = run(t, "media", "title", file, "@O3@", "Example portrait", "--file", `photos\a.jpg`, "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("named: exit = %d, stderr = %q", code, stderr)
	}
	if want := "@O3@\tset\tphotos/a.jpg\tExample portrait\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	want := replaceOnce(t, mediaTitle70GED, "1 FILE photos/a.jpg\n2 FORM image/jpeg\n", "1 FILE photos/a.jpg\n2 FORM image/jpeg\n2 TITL Example portrait\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}

func TestMediaTitleRefuses(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"not OBJE", []string{"@I1@", "x"}, "@I1@ is a INDI record; want an OBJE record"},
		{"unknown", []string{"@O9@", "x"}, "no such record: @O9@"},
		{"no such file", []string{"@O3@", "x", "--file", "photos/c.jpg"}, "@O3@ has 0 FILE lines naming photos/c.jpg; want exactly one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.ged")
			code, stdout, stderr := run(t, append([]string{"media", "title", file, "-o", out}, tt.args...)...)
			if code != ExitError || stdout != "" {
				t.Fatalf("exit = %d, stdout = %q", code, stdout)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr = %q, want %q", stderr, tt.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("output written: %v", err)
			}
		})
	}
}

func TestMediaTitleBatch(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	batch := writeTemp(t, "titles.tsv", "# xref\ttitle\tfile\n"+
		"O1\tAda, 1920\n"+
		"\n"+
		"@O2@\tBen, 1922\n"+
		"O3\tb\tphotos/b.jpg\n")
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "--batch", batch, "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	wantOut := "@O1@\treplaced\tphotos/scan0001.jpg\tAda, 1920\n" +
		"@O2@\tset\tphotos/scan0002.jpg\tBen, 1922\n" +
		"@O3@\tunchanged\tphotos/b.jpg\tb\n"
	if stdout != wantOut {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, wantOut)
	}
	want := replaceOnce(t, mediaTitle70GED, "2 TITL scan0001\n", "2 TITL Ada, 1920\n")
	want = replaceOnce(t, want, "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n", "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n2 TITL Ben, 1922\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}

func TestMediaTitleBatchAllOrNone(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	batch := writeTemp(t, "titles.tsv", "O1\tAda\n"+
		"I1\tAda\n"+
		"O3\tAda\n"+
		"O1\tAda\n")
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "--batch", batch, "-o", out)
	if code != ExitError || stdout != "" {
		t.Fatalf("exit = %d, stdout = %q", code, stdout)
	}
	for _, want := range []string{"line 2: @I1@ is a INDI record; want an OBJE record", "line 3: @O3@ has 2 FILE lines", "line 4: @O1@ is already titled by line 1"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "line 1:") {
		t.Errorf("stderr reports the good row:\n%s", stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output written despite failed rows: %v", err)
	}
}

// mediaTitle55GED has OBJE records in the GEDCOM 5.5 layout: @O1@ with a
// TITL beside FILE, @O2@ with none.
const mediaTitle55GED = `0 HEAD
1 SOUR gedcom-cli-test
1 GEDC
2 VERS 5.5
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
0 @O1@ OBJE
1 FORM jpeg
1 FILE photos/scan0001.jpg
1 TITL scan0001
0 @O2@ OBJE
1 FORM jpeg
1 FILE photos/scan0002.jpg
0 TRLR
`

func TestMediaTitle55(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle55GED)
	batch := writeTemp(t, "titles.tsv", "O1\tAda, 1920\nO2\tBen, 1922\n")
	out := filepath.Join(t.TempDir(), "out.ged")
	code, _, stderr := run(t, "media", "title", file, "--batch", batch, "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := replaceOnce(t, mediaTitle55GED, "1 TITL scan0001\n", "1 TITL Ada, 1920\n")
	// gedcom-go places a new record-level TITL before FILE.
	want = replaceOnce(t, want, "1 FILE photos/scan0002.jpg\n", "1 TITL Ben, 1922\n1 FILE photos/scan0002.jpg\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}

func TestMediaTitleUsage(t *testing.T) {
	file, _ := mediaFixture(t, mediaTitle70GED)
	out := filepath.Join(t.TempDir(), "out.ged")
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"no output", []string{file, "O1", "x"}, ExitUsage},
		{"output is input", []string{file, "O1", "x", "-o", file}, ExitUsage},
		{"no title", []string{file, "O1", "-o", out}, ExitUsage},
		{"empty title", []string{file, "O1", "", "-o", out}, ExitUsage},
		{"batch and xref", []string{file, "O1", "x", "--batch", "x.tsv", "-o", out}, ExitUsage},
		{"batch and file", []string{file, "--batch", "x.tsv", "--file", "a.jpg", "-o", out}, ExitUsage},
		{"missing batch", []string{file, "--batch", filepath.Join(t.TempDir(), "nope.tsv"), "-o", out}, ExitError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := run(t, append([]string{"media", "title"}, tt.args...)...)
			if code != tt.want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.want, stderr)
			}
		})
	}
	if readFile(t, file) != mediaTitle70GED {
		t.Error("input file changed")
	}
}

// mediaTitleSharedGED has a record-level TITL shared by two FILE lines; VERS
// is replaced per version.
const mediaTitleSharedGED = `0 HEAD
1 GEDC
2 VERS 7.0
0 @O1@ OBJE
1 TITL Shared
1 FILE photos/a.jpg
2 FORM image/jpeg
1 FILE photos/b.jpg
2 FORM image/jpeg
0 TRLR
`

func TestMediaTitleSharedTitle(t *testing.T) {
	// 7.0: the named FILE gets its own title; the shared one is kept.
	file, _ := mediaFixture(t, mediaTitleSharedGED)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr := run(t, "media", "title", file, "@O1@", "Example portrait", "--file", "photos/a.jpg", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "@O1@\tset\tphotos/a.jpg\tExample portrait\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	want := replaceOnce(t, mediaTitleSharedGED, "1 FILE photos/a.jpg\n2 FORM image/jpeg\n", "1 FILE photos/a.jpg\n2 FORM image/jpeg\n2 TITL Example portrait\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}

	// 5.5: a new title would go beside both FILEs, so it is refused.
	file, _ = mediaFixture(t, replaceOnce(t, mediaTitleSharedGED, "2 VERS 7.0\n", "2 VERS 5.5\n"))
	out = filepath.Join(t.TempDir(), "out.ged")
	code, stdout, stderr = run(t, "media", "title", file, "@O1@", "Example portrait", "--file", "photos/a.jpg", "-o", out)
	if code != ExitError || stdout != "" {
		t.Fatalf("5.5: exit = %d, stdout = %q", code, stdout)
	}
	if want := "@O1@ has 2 FILE lines; a GEDCOM 5.5 TITL beside them would title them all"; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output written: %v", err)
	}
}

func TestMediaTitleSet551(t *testing.T) {
	ged := replaceOnce(t, mediaTitle70GED, "2 VERS 7.0\n", "2 VERS 5.5.1\n")
	file, _ := mediaFixture(t, ged)
	out := filepath.Join(t.TempDir(), "out.ged")
	code, _, stderr := run(t, "media", "title", file, "@O2@", "Example portrait", "-o", out)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := replaceOnce(t, ged, "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n", "1 FILE photos/scan0002.jpg\n2 FORM image/jpeg\n2 TITL Example portrait\n")
	if got := readFile(t, out); got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}
