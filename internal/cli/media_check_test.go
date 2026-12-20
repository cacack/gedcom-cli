package cli

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// cropGED is a 7.0 file in which @I1@ links @O1@ with the given CROP lines.
func cropGED(crop string) string {
	return `0 HEAD
1 GEDC
2 VERS 7.0
0 @I1@ INDI
1 NAME Ada /Example/
1 OBJE @O1@
2 CROP
` + crop + `0 @O1@ OBJE
1 FILE photos/ada.png
2 FORM image/png
0 TRLR
`
}

// writePNG writes a blank PNG of the given size to p.
func writePNG(t *testing.T, p string, width, height int) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
}

// cropFixture writes ged with photos/ada.png as a PNG of the given size.
func cropFixture(t *testing.T, ged string, width, height int) (file, root string) {
	t.Helper()
	file, root = mediaFixture(t, ged, "photos/ada.png")
	writePNG(t, filepath.Join(root, "photos", "ada.png"), width, height)
	return file, root
}

func decodeMediaCheck(t *testing.T, stdout string) mediaCheckReport {
	t.Helper()
	var report mediaCheckReport
	dec := json.NewDecoder(strings.NewReader(stdout))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&report); err != nil {
		t.Fatalf("stdout is not a media check report: %v\n%s", err, stdout)
	}
	return report
}

func TestMediaCheckCropOutside(t *testing.T) {
	ged := cropGED("3 TOP 10\n3 LEFT 10\n3 HEIGHT 100\n3 WIDTH 100\n")
	file, root := cropFixture(t, ged, 50, 50)
	code, stdout, stderr := run(t, "media", "check", "--root", root, file)
	if code != ExitFound {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, ExitFound, stderr)
	}
	if want := "gedcom: 1 crop outside its image in " + file + "\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	want := "ok\t@O1@\tline 13\tphotos/ada.png\n" +
		"crop\t@I1@\t@O1@\tphotos/ada.png\tleft 10 top 10 width 100 height 100\timage 50x50\n"
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}

	code, stdout, _ = run(t, "media", "check", "--format", "json", "--root", root, file)
	if code != ExitFound {
		t.Errorf("json: exit = %d, want %d", code, ExitFound)
	}
	report := decodeMediaCheck(t, stdout)
	wantCrop := cropRef{From: "@I1@", Media: "@O1@", File: "photos/ada.png",
		Crop: cropRegion{Left: 10, Top: 10, Width: 100, Height: 100}, Image: &imageSize{Width: 50, Height: 50}}
	if len(report.Crops) != 1 || !reflect.DeepEqual(report.Crops[0], wantCrop) {
		t.Errorf("crops = %+v, want [%+v]", report.Crops, wantCrop)
	}
	if len(report.UncheckedCrops) != 0 {
		t.Errorf("unchecked_crops = %+v, want none", report.UncheckedCrops)
	}
}

func TestMediaCheckCropInside(t *testing.T) {
	ged := cropGED("3 TOP 10\n3 LEFT 10\n3 HEIGHT 100\n3 WIDTH 100\n")
	file, root := cropFixture(t, ged, 200, 200)
	code, stdout, stderr := run(t, "media", "check", "--root", root, file)
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if want := "ok\t@O1@\tline 13\tphotos/ada.png\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	_, stdout, _ = run(t, "media", "check", "--format", "json", "--root", root, file)
	report := decodeMediaCheck(t, stdout)
	if report.Crops == nil || len(report.Crops) != 0 || report.UncheckedCrops == nil || len(report.UncheckedCrops) != 0 {
		t.Errorf("crops = %+v, unchecked_crops = %+v, want [] and []", report.Crops, report.UncheckedCrops)
	}
}

// TestMediaCheckCropToEdge checks that a crop with no WIDTH or HEIGHT runs
// from its LEFT and TOP to the image's edge.
func TestMediaCheckCropToEdge(t *testing.T) {
	for _, tc := range []struct {
		name, crop string
		outside    bool
	}{
		{"inside", "3 TOP 10\n3 LEFT 10\n", false},
		{"no values", "", false},
		{"left at the edge", "3 LEFT 50\n", true},
		{"top past the edge", "3 TOP 60\n", true},
		{"width only, inside", "3 LEFT 10\n3 WIDTH 40\n", false},
		{"width only, past the edge", "3 LEFT 10\n3 WIDTH 41\n", true},
		{"height only, past the edge", "3 TOP 49\n3 HEIGHT 2\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, root := cropFixture(t, cropGED(tc.crop), 50, 50)
			code, stdout, stderr := run(t, "media", "check", "--format", "json", "--root", root, file)
			report := decodeMediaCheck(t, stdout)
			if got := len(report.Crops) == 1; got != tc.outside {
				t.Errorf("outside = %v, want %v (crops %+v)", got, tc.outside, report.Crops)
			}
			if want := map[bool]int{false: ExitOK, true: ExitFound}[tc.outside]; code != want {
				t.Errorf("exit = %d, want %d (stderr %q)", code, want, stderr)
			}
		})
	}
}

// cropUncheckedGED links @O1@ (a missing file), @O2@ (a file that is not an
// image), @O3@ (a URL) and @O9@ (no record) with a CROP each.
const cropUncheckedGED = `0 HEAD
1 GEDC
2 VERS 7.0
0 @I1@ INDI
1 NAME Ada /Example/
1 OBJE @O1@
2 CROP
3 LEFT 10
1 OBJE @O2@
2 CROP
3 TOP 5
0 @S1@ SOUR
1 TITL Example Parish Register
1 OBJE @O3@
2 CROP
1 OBJE @O9@
2 CROP
0 @O1@ OBJE
1 FILE photos/gone.png
2 FORM image/png
0 @O2@ OBJE
1 FILE photos/notes.png
2 FORM image/png
0 @O3@ OBJE
1 FILE https://example.com/ada.png
2 FORM image/png
0 TRLR
`

func TestMediaCheckCropUnchecked(t *testing.T) {
	file, root := mediaFixture(t, cropUncheckedGED, "photos/notes.png")
	code, stdout, stderr := run(t, "media", "check", "--root", root, file)
	if code != ExitFound {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, ExitFound, stderr)
	}
	if want := "gedcom: 1 missing media file in " + file + "\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	want := "missing\t@O1@\tline 19\tphotos/gone.png\n" +
		"ok\t@O2@\tline 22\tphotos/notes.png\n" +
		"url\t@O3@\tline 25\thttps://example.com/ada.png\n" +
		"crop-unchecked\t@I1@\t@O1@\tphotos/gone.png\tleft 10 top 0\tmissing\n" +
		"crop-unchecked\t@I1@\t@O2@\tphotos/notes.png\tleft 0 top 5\tnot-an-image\n" +
		"crop-unchecked\t@S1@\t@O3@\thttps://example.com/ada.png\tleft 0 top 0\turl\n" +
		"crop-unchecked\t@S1@\t@O9@\t\tleft 0 top 0\tno-media-record\n"
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}

	_, stdout, _ = run(t, "media", "check", "--format", "json", "--root", root, file)
	report := decodeMediaCheck(t, stdout)
	if len(report.Crops) != 0 {
		t.Errorf("crops = %+v, want none", report.Crops)
	}
	var reasons []string
	for _, crop := range report.UncheckedCrops {
		if crop.Image != nil {
			t.Errorf("unchecked crop %+v has an image size", crop)
		}
		reasons = append(reasons, string(crop.Reason))
	}
	if got := strings.Join(reasons, ","); got != "missing,not-an-image,url,no-media-record" {
		t.Errorf("reasons = %s", got)
	}
}

// TestMediaCheckCropAndMissing checks that both problems are named when a
// file has a missing reference and a crop outside its image.
func TestMediaCheckCropAndMissing(t *testing.T) {
	ged := strings.Replace(cropGED("3 LEFT 60\n"), "0 TRLR\n", "0 @O2@ OBJE\n1 FILE photos/gone.png\n2 FORM image/png\n0 TRLR\n", 1)
	file, root := cropFixture(t, ged, 50, 50)
	code, _, stderr := run(t, "media", "check", "--root", root, file)
	if code != ExitFound {
		t.Fatalf("exit = %d, want %d", code, ExitFound)
	}
	if want := "gedcom: 1 missing media file and 1 crop outside its image in " + file + "\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}
