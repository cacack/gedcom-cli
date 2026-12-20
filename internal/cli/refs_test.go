package cli

import (
	"reflect"
	"strings"
	"testing"
)

// refsFixture has a media record pointed at from a person, a family and a
// citation inside an event, a submitter the header points at, and a family
// nothing points at.
const refsFixture = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n1 SUBM @U1@\n" +
	"0 @U1@ SUBM\n1 NAME Test Submitter\n" +
	"0 @I1@ INDI\n1 NAME Ada /Example/\n1 BIRT\n2 SOUR @S1@\n3 OBJE @O1@\n1 OBJE @O1@\n" +
	"0 @F1@ FAM\n1 WIFE @I1@\n1 OBJE @O1@\n" +
	"0 @S1@ SOUR\n1 TITL Example register\n" +
	"0 @O1@ OBJE\n1 FILE photos/ada.jpg\n" +
	"0 TRLR\n"

func TestRefsText(t *testing.T) {
	path := writeTemp(t, "refs.ged", refsFixture)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"one xref", []string{"@O1@"}, "@I1@\tINDI.BIRT.SOUR.OBJE\t@O1@\n@I1@\tINDI.OBJE\t@O1@\n@F1@\tFAM.OBJE\t@O1@\n"},
		{"header", []string{"U1"}, "-\tHEAD.SUBM\t@U1@\n"},
		// In the order given, each xref once.
		{"several", []string{"I1", "S1", "I1"}, "@F1@\tFAM.WIFE\t@I1@\n@I1@\tINDI.BIRT.SOUR\t@S1@\n"},
		{"nothing points at it", []string{"@F1@"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"refs", path}, tt.args...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout = %q, want %q", stdout, tt.want)
			}
		})
	}
}

func TestRefsJSON(t *testing.T) {
	path := writeTemp(t, "refs.ged", refsFixture)
	code, stdout, stderr := run(t, "refs", "--format", "json", path, "U1", "S1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]string
	if err := unmarshalKey([]byte(stdout), "references", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := []map[string]string{
		{"from": "", "path": "HEAD.SUBM", "to": "@U1@"},
		{"from": "@I1@", "path": "INDI.BIRT.SOUR", "to": "@S1@"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	code, stdout, _ = run(t, "refs", "--format", "json", path, "F1")
	if code != ExitOK || stdout != "{\n  \"references\": []\n}\n" {
		t.Errorf("nothing points at it: exit = %d, stdout = %q, want an empty references", code, stdout)
	}
}

// TestRefsStdin checks "-": xrefs read from stdin are answered as the same
// xrefs given as arguments, where "-" stands.
func TestRefsStdin(t *testing.T) {
	path := writeTemp(t, "refs.ged", refsFixture)
	_, want, _ := run(t, "refs", path, "U1", "S1", "I1")
	code, stdout, stderr := runStdin(t, "S1\n@I1@\n", "refs", path, "U1", "-")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestRefsExitCodes(t *testing.T) {
	path := writeTemp(t, "refs.ged", refsFixture)
	dup := writeTemp(t, "dup.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @I1@ INDI\n1 NAME Ada /Example/\n0 @I1@ INDI\n1 NAME Ben /Example/\n0 @F1@ FAM\n1 WIFE @I1@\n0 TRLR\n")
	tests := []struct {
		name, stdin, wantErr string
		args                 []string
		want                 int
	}{
		{"no such record", "", "no such record: @O9@", []string{"refs", path, "O1", "O9"}, ExitError},
		{"defined twice", "", "more than once", []string{"refs", dup, "I1"}, ExitError},
		{"missing file", "", "", []string{"refs", "testdata/does-not-exist.ged", "O1"}, ExitError},
		{"no xref", "", "", []string{"refs", path}, ExitUsage},
		{"empty stdin", "", "no xrefs on stdin", []string{"refs", path, "-"}, ExitError},
		{"stdin twice", "O1", `"-" may be given only once`, []string{"refs", path, "-", "-"}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runStdin(t, tt.stdin, tt.args...)
			if code != tt.want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tt.want, stderr)
			}
			if stdout != "" || stderr == "" || !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stdout = %q, stderr = %q; want only the error, containing %q", stdout, stderr, tt.wantErr)
			}
		})
	}
}

// refsMediaFixture is the example of issue 128: @I1@ cites @S1@ under its
// death, with a PAGE and a media link, and directly, with a media link and
// no PAGE. @S2@ is cited with no media under its citation; @S3@ is cited
// with an inline media link only.
const refsMediaFixture = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n" +
	"0 @I1@ INDI\n1 NAME Ada /Example/\n1 DEAT\n2 SOUR @S1@\n3 PAGE p. 4\n3 OBJE @O1@\n" +
	"1 SOUR @S1@\n2 OBJE @O2@\n1 SOUR @S2@\n2 PAGE p. 9\n" +
	"1 SOUR @S3@\n2 OBJE\n3 FILE photos/inline.jpg\n" +
	"0 @S1@ SOUR\n1 TITL Example register\n" +
	"0 @S2@ SOUR\n1 TITL Example census\n" +
	"0 @S3@ SOUR\n1 TITL Example album\n" +
	"0 @O1@ OBJE\n1 FILE photos/death.jpg\n" +
	"0 @O2@ OBJE\n1 FILE photos/ada.jpg\n" +
	"0 TRLR\n"

func TestRefsMedia(t *testing.T) {
	path := writeTemp(t, "refs-media.ged", refsMediaFixture)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"source", []string{"@S1@"}, "@I1@\tINDI.DEAT.SOUR.OBJE\t@S1@\t@O1@\tp. 4\n@I1@\tINDI.SOUR.OBJE\t@S1@\t@O2@\t\n"},
		{"citations with no media", []string{"S2"}, ""},
		{"inline media only", []string{"S3"}, ""},
		{"several, each once", []string{"S2", "S1", "S1"}, "@I1@\tINDI.DEAT.SOUR.OBJE\t@S1@\t@O1@\tp. 4\n@I1@\tINDI.SOUR.OBJE\t@S1@\t@O2@\t\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, append([]string{"refs", "--media", path}, tt.args...)...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout = %q, want %q", stdout, tt.want)
			}
		})
	}
}

func TestRefsMediaJSON(t *testing.T) {
	path := writeTemp(t, "refs-media.ged", refsMediaFixture)
	code, stdout, stderr := run(t, "refs", "--media", "--format", "json", path, "S1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]string
	if err := unmarshalKey([]byte(stdout), "links", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := []map[string]string{
		{"from": "@I1@", "path": "INDI.DEAT.SOUR.OBJE", "source": "@S1@", "media": "@O1@", "page": "p. 4"},
		{"from": "@I1@", "path": "INDI.SOUR.OBJE", "source": "@S1@", "media": "@O2@", "page": ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	code, stdout, _ = run(t, "refs", "--media", "--format", "json", path, "S2")
	if code != ExitOK || stdout != "{\n  \"links\": []\n}\n" {
		t.Errorf("no media: exit = %d, stdout = %q, want an empty links", code, stdout)
	}
}

// TestRefsMediaRedactLiving checks that a living person's citation keeps its
// xrefs and path but not its PAGE.
func TestRefsMediaRedactLiving(t *testing.T) {
	living := writeTemp(t, "refs-media-living.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @I1@ INDI\n1 NAME Cleo /Example/\n1 BIRT\n2 DATE 1 JAN 1990\n2 SOUR @S1@\n3 PAGE Birth entry of Cleo\n3 OBJE @O1@\n"+
		"0 @I2@ INDI\n1 NAME Ann /Example/\n1 DEAT\n2 DATE 1 JAN 1890\n2 SOUR @S1@\n3 PAGE p. 4\n3 OBJE @O1@\n"+
		"0 @S1@ SOUR\n1 TITL Example register\n0 @O1@ OBJE\n1 FILE photos/a.jpg\n0 TRLR\n")
	code, stdout, stderr := run(t, "refs", "--media", "--redact-living", living, "S1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	want := "@I1@\tINDI.BIRT.SOUR.OBJE\t@S1@\t@O1@\tLiving\n@I2@\tINDI.DEAT.SOUR.OBJE\t@S1@\t@O1@\tp. 4\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestRefsMediaRedactLivingFamily checks that a citation a living person's
// family holds loses its PAGE, in JSON too.
func TestRefsMediaRedactLivingFamily(t *testing.T) {
	living := writeTemp(t, "refs-media-fam.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @I1@ INDI\n1 NAME Cleo /Example/\n1 BIRT\n2 DATE 1 JAN 1990\n1 FAMS @F1@\n"+
		"0 @F1@ FAM\n1 WIFE @I1@\n1 MARR\n2 SOUR @S1@\n3 PAGE Marriage of Cleo\n3 OBJE @O1@\n"+
		"0 @S1@ SOUR\n1 TITL Example register\n0 @O1@ OBJE\n1 FILE photos/a.jpg\n0 TRLR\n")
	code, stdout, stderr := run(t, "refs", "--media", "--redact-living", "--format", "json", living, "S1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	var got []map[string]string
	if err := unmarshalKey([]byte(stdout), "links", &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := []map[string]string{{"from": "@F1@", "path": "FAM.MARR.SOUR.OBJE", "source": "@S1@", "media": "@O1@", "page": "Living"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestRefsMediaRedactLivingDuplicateHolder checks that a living person whose
// xref an earlier, dead person also carries still loses the PAGE: the
// citation is hidden by the record it sits in, not by its holder's xref.
func TestRefsMediaRedactLivingDuplicateHolder(t *testing.T) {
	living := writeTemp(t, "refs-media-dup-holder.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @I1@ INDI\n1 NAME Ann /Example/\n1 DEAT\n2 DATE 1 JAN 1890\n2 SOUR @S1@\n3 PAGE p. 4\n3 OBJE @O1@\n"+
		"0 @I1@ INDI\n1 NAME Cleo /Example/\n1 BIRT\n2 DATE 1 JAN 1990\n2 SOUR @S1@\n3 PAGE Birth entry of Cleo\n3 OBJE @O1@\n"+
		"0 @S1@ SOUR\n1 TITL Example register\n0 @O1@ OBJE\n1 FILE photos/a.jpg\n0 TRLR\n")
	code, stdout, stderr := run(t, "refs", "--media", "--redact-living", living, "S1")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "Cleo") {
		t.Errorf("a living person's PAGE leaked:\n%s", stdout)
	}
}

// TestRefsMediaHeader checks that a citation in the header is held by "-" in
// text and null in JSON.
func TestRefsMediaHeader(t *testing.T) {
	path := writeTemp(t, "refs-media-head.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n1 NOTE Compiled\n2 SOUR @S1@\n3 PAGE p. 1\n3 OBJE @O1@\n"+
		"0 @S1@ SOUR\n1 TITL Example register\n0 @O1@ OBJE\n1 FILE photos/a.jpg\n0 TRLR\n")
	code, stdout, stderr := run(t, "refs", "--media", "--redact-living", path, "S1")
	if want := "-\tHEAD.NOTE.SOUR.OBJE\t@S1@\t@O1@\tp. 1\n"; code != ExitOK || stdout != want {
		t.Errorf("exit = %d, stdout = %q, stderr = %q; want %q", code, stdout, stderr, want)
	}
	code, stdout, stderr = run(t, "refs", "--media", "--format", "json", path, "S1")
	if code != ExitOK || !strings.Contains(stdout, `"from": null`) {
		t.Errorf("exit = %d, stdout = %q, stderr = %q; want a from of null", code, stdout, stderr)
	}
}

func TestRefsMediaExitCodes(t *testing.T) {
	path := writeTemp(t, "refs-media.ged", refsMediaFixture)
	dup := writeTemp(t, "dup.ged", "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n"+
		"0 @S1@ SOUR\n1 TITL A\n0 @S1@ SOUR\n1 TITL B\n0 TRLR\n")
	tests := []struct {
		name, wantErr string
		args          []string
	}{
		{"not a source", "--media takes source records: @I1@ is INDI", []string{"refs", "--media", path, "S1", "I1"}},
		{"no such record", "no such record: @S9@", []string{"refs", "--media", path, "S9"}},
		{"defined twice", "more than once", []string{"refs", "--media", dup, "S1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != ExitError {
				t.Errorf("exit = %d, want %d (stderr %q)", code, ExitError, stderr)
			}
			if stdout != "" || !strings.Contains(stderr, tt.wantErr) {
				t.Errorf("stdout = %q, stderr = %q; want only the error, containing %q", stdout, stderr, tt.wantErr)
			}
		})
	}
}

func TestRefsHelpMedia(t *testing.T) {
	code, stdout, _ := run(t, "refs", "--help")
	if code != ExitOK || !strings.Contains(stdout, "--media takes source xrefs") || !strings.Contains(stdout, "gedcom refs --media family.ged @S1@") {
		t.Errorf("refs --help does not describe --media:\n%s", stdout)
	}
}
