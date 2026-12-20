package cli

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // registers GIF for image.DecodeConfig
	_ "image/jpeg" // registers JPEG
	_ "image/png"  // registers PNG
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cacack/gedcom-go/v3/gedcom"
	"github.com/spf13/cobra"
)

// Statuses of a FILE reference, as media check reports them.
const (
	statusOK           = "ok"
	statusMissing      = "missing"
	statusEmpty        = "empty"
	statusURL          = "url"
	statusAbsolute     = "absolute"
	statusOutside      = "outside"
	statusUnreferenced = "unreferenced"
)

// mediaRef is one FILE reference and what it resolved to.
type mediaRef struct {
	XRef   string    `json:"xref"`
	Line   optInt    `json:"line"`
	File   optString `json:"media_file"`
	Status string    `json:"status"`
}

type mediaCheckReport struct {
	File       string     `json:"file"`
	Root       string     `json:"root"`
	References []mediaRef `json:"references"`
	// Unreferenced is set only with --unreferenced.
	Unreferenced *[]string `json:"unreferenced,omitempty"`
	// Crops are the crops that lie outside their image.
	Crops []cropRef `json:"crops_outside"`
	// UncheckedCrops are the crops whose image could not be read.
	UncheckedCrops []cropRef `json:"unchecked_crops"`
}

func newMediaCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check <file> --root <dir>",
		Short: "Report whether each FILE reference resolves to a file under a media folder, and each CROP lies inside its image",
		Long: `Report every FILE reference in the file's records, in file order, with its
status:

  ok        a relative path naming a file under --root
  missing   a relative path naming no file under --root
  empty     no value: the media is not a local file
  url       a URL (it starts with a scheme such as https: or file:)
  absolute  a rooted path (/x, \x or C:\x), which is not resolved
  outside   a relative path that climbs out of --root (../x), not resolved

Relative paths are resolved against --root, with \ read as a separator as
older Windows programs wrote it. FILE translations (7.0 FILE.TRAN) are not
checked.

--unreferenced also lists the files under --root that no FILE names, as paths
relative to --root. Hidden files and folders (a name starting with ".") are
skipped. A file a reference resolves to counts as referenced even when the
names differ in case or Unicode form, as they may on macOS and network shares.

Each CROP (GEDCOM 7.0) on an individual's, family's or source's own media
link is checked against the pixel size of the image it applies to: the first
FILE of the linked OBJE record, resolved under --root as above. LEFT and TOP
default to 0, and a WIDTH or HEIGHT not given runs from LEFT or TOP to the
image's edge, as the specification reads it. A crop that does not lie wholly
inside its image is reported. A crop whose file does not resolve, or is not a
PNG, JPEG or GIF image this tool can read, is reported as not checked, with
the reason: the FILE's status above, no-media-record (the link names no OBJE
record), no-file (the record has no FILE) or not-an-image. Links nested deeper, on an event or citation, are not checked.

Text output is tab-separated with no header: status, xref, line, file. An
unreferenced file is a line with status "unreferenced" and no xref or line.
A crop is a line with status "crop": the linking record, the OBJE record,
the file, the crop and the image's size. A crop not checked is a line with
status "crop-unchecked": the linking record, the OBJE record, the file, the
crop and the reason. --format json lists them under "crops_outside" and
"unchecked_crops", each with from, media, file (null when not known), crop
(left, top, and width and height, null when not given), image (the image's
width and height, null for a crop not checked) and reason (null for a crop
checked).

Exit 1 when any reference is missing or any crop lies outside its image.`,
		Example: `  gedcom media check --root media family.ged
  gedcom media check --root media --unreferenced family.ged
  gedcom media check --root media --format json family.ged | jq '.references[] | select(.status == "missing")'
  gedcom media check --root media --format json family.ged | jq '.crops_outside[]'`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := outputFormat(cmd)
			if err != nil {
				return err
			}
			root, err := cmd.Flags().GetString("root")
			if err != nil {
				return err
			}
			if root == "" {
				return usageError{errors.New("--root is required")}
			}
			if info, err := os.Stat(root); err != nil {
				return err
			} else if !info.IsDir() {
				return fmt.Errorf("--root %s is not a folder", root)
			}
			unreferenced, err := cmd.Flags().GetBool("unreferenced")
			if err != nil {
				return err
			}
			doc, err := decodeFile(args[0])
			if err != nil {
				return err
			}
			report, err := checkMedia(doc, args[0], root, unreferenced)
			if err != nil {
				return err
			}
			if format == formatJSON {
				err = writeJSON(cmd.OutOrStdout(), report)
			} else {
				err = writeMediaCheckText(cmd.OutOrStdout(), report)
			}
			if err != nil {
				return err
			}
			missing := 0
			for _, ref := range report.References {
				if ref.Status == statusMissing {
					missing++
				}
			}
			var problems []string
			if missing == 1 {
				problems = append(problems, "1 missing media file")
			} else if missing > 1 {
				problems = append(problems, fmt.Sprintf("%d missing media files", missing))
			}
			if n := len(report.Crops); n == 1 {
				problems = append(problems, "1 crop outside its image")
			} else if n > 1 {
				problems = append(problems, fmt.Sprintf("%d crops outside their image", n))
			}
			if len(problems) > 0 {
				return found(fmt.Errorf("%s in %s", strings.Join(problems, " and "), inputName(args[0])))
			}
			return nil
		},
	}
	cmd.Flags().String("root", "", "media folder that relative FILE paths resolve against (required)")
	cmd.Flags().Bool("unreferenced", false, "also list files under --root that no FILE references")
	return cmd
}

// checkMedia resolves every FILE line in doc's records against root.
func checkMedia(doc *gedcom.Document, file, root string, withUnreferenced bool) (*mediaCheckReport, error) {
	report := &mediaCheckReport{File: inputName(file), Root: root, References: []mediaRef{}}
	referenced := &referencedFiles{names: map[string]bool{}, bySize: map[int64][]os.FileInfo{}}
	for _, record := range doc.Records {
		for _, tag := range record.Tags {
			if tag == nil || tag.Tag != "FILE" {
				continue
			}
			status, rel, info := resolveMediaFile(root, tag.Value)
			if rel != "" {
				referenced.names[rel] = true
			}
			if info != nil {
				referenced.bySize[info.Size()] = append(referenced.bySize[info.Size()], info)
			}
			report.References = append(report.References, mediaRef{XRef: record.XRef, Line: optInt(tag.LineNumber), File: optString(tag.Value), Status: status})
		}
	}
	report.Crops, report.UncheckedCrops = checkCrops(doc, root)
	if withUnreferenced {
		files, err := unreferencedFiles(root, referenced)
		if err != nil {
			return nil, err
		}
		report.Unreferenced = &files
	}
	return report, nil
}

// resolveMediaFile is the status of a FILE value under root. For a relative
// path inside root it also returns the path, normalized, and for one that
// names a file there, that file.
func resolveMediaFile(root, value string) (status, rel string, info os.FileInfo) {
	switch {
	case strings.TrimSpace(value) == "":
		return statusEmpty, "", nil
	case urlRef.MatchString(value):
		return statusURL, "", nil
	case absoluteRef.MatchString(value):
		return statusAbsolute, "", nil
	case escapesRoot(normalizeMediaPath(value)):
		return statusOutside, "", nil
	}
	rel = normalizeMediaPath(value)
	if info = statMediaFile(root, rel); info == nil {
		return statusMissing, rel, nil
	}
	return statusOK, rel, info
}

// referencedFiles is what the FILE references under a root name: their
// normalized paths, and the files the resolved ones stat to, by size.
type referencedFiles struct {
	names  map[string]bool
	bySize map[int64][]os.FileInfo
}

// has reports whether the file d at p, rel under the root, is referenced: by
// its path, or as the same file a reference resolved to under another
// spelling (case or Unicode form, on a filesystem that ignores them).
func (r *referencedFiles) has(p, rel string, d fs.DirEntry) (bool, error) {
	if r.names[rel] {
		return true, nil
	}
	entry, err := d.Info()
	if err != nil {
		return false, err
	}
	candidates := r.bySize[entry.Size()]
	if len(candidates) == 0 {
		return false, nil
	}
	info, err := os.Stat(p)
	if err != nil {
		return false, err
	}
	for _, ref := range candidates {
		if os.SameFile(info, ref) {
			return true, nil
		}
	}
	return false, nil
}

// unreferencedFiles lists, in lexical order, the files under root that are not
// referenced, skipping hidden files and folders. A root that is a symlink is
// followed.
func unreferencedFiles(root string, referenced *referencedFiles) ([]string, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	files := []string{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		ok, err := referenced.has(p, rel, d)
		if err != nil {
			return err
		}
		if !ok {
			files = append(files, rel)
		}
		return nil
	})
	return files, err
}

func writeMediaCheckText(w io.Writer, report *mediaCheckReport) error {
	for _, ref := range report.References {
		if _, err := fmt.Fprintf(w, "%s\t%s\tline %d\t%s\n", ref.Status, ref.XRef, ref.Line, oneLine(string(ref.File))); err != nil {
			return err
		}
	}
	if report.Unreferenced != nil {
		for _, file := range *report.Unreferenced {
			if _, err := fmt.Fprintf(w, "%s\t\t\t%s\n", statusUnreferenced, oneLine(file)); err != nil {
				return err
			}
		}
	}
	for _, crop := range report.Crops {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\timage %dx%d\n", statusCrop, crop.From, crop.Media, oneLine(string(crop.File)), crop.Crop, crop.Image.Width, crop.Image.Height); err != nil {
			return err
		}
	}
	for _, crop := range report.UncheckedCrops {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", statusCropUnchecked, crop.From, crop.Media, oneLine(string(crop.File)), crop.Crop, crop.Reason); err != nil {
			return err
		}
	}
	return nil
}

// Statuses of a CROP, as media check reports them.
const (
	statusCrop          = "crop"
	statusCropUnchecked = "crop-unchecked"
)

// Reasons a CROP is not checked. The full set a cropRef.Reason takes is these
// and the FILE statuses other than statusOK (statusMissing, statusEmpty,
// statusURL, statusAbsolute, statusOutside), so renaming one of those changes
// the reason media check reports.
const (
	reasonNoMediaRecord = "no-media-record"
	reasonNoFile        = "no-file"
	reasonNotImage      = "not-an-image"
)

// cropRef is a CROP on a record's media link and the file it applies to.
type cropRef struct {
	From  string     `json:"from"`
	Media optString  `json:"media"`
	File  optString  `json:"media_file"`
	Crop  cropRegion `json:"crop"`
	// Image is set on a crop that was checked.
	Image *imageSize `json:"image"`
	// Reason is set on a crop that was not checked: a reason* constant or
	// the status of a FILE that does not resolve.
	Reason optString `json:"reason"`
}

// cropRegion is a CROP's values; a width or height of 0 was not given.
type cropRegion struct {
	Left   int    `json:"left"`
	Top    int    `json:"top"`
	Width  optInt `json:"width"`
	Height optInt `json:"height"`
}

type imageSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// checkCrops checks every CROP on a record-level media link in doc against
// the pixel size of the image it applies to, the first FILE of the linked
// media record, resolved under root. It returns the crops that lie outside
// their image and those it could not check.
func checkCrops(doc *gedcom.Document, root string) (outside, unchecked []cropRef) {
	outside, unchecked = []cropRef{}, []cropRef{}
	for _, record := range doc.Records {
		links, _ := record.MediaLinks()
		for _, link := range links {
			if link == nil || link.Crop == nil {
				continue
			}
			crop := cropRegion{Left: link.Crop.Left, Top: link.Crop.Top, Width: optInt(link.Crop.Width), Height: optInt(link.Crop.Height)}
			ref := cropRef{From: record.XRef, Media: optString(link.MediaXRef), Crop: crop}
			files := link.Files
			if link.MediaXRef != "" {
				object := doc.GetMediaObject(link.MediaXRef)
				if object == nil {
					ref.Reason = reasonNoMediaRecord
					unchecked = append(unchecked, ref)
					continue
				}
				files = object.Files
			}
			if len(files) == 0 || files[0] == nil {
				ref.Reason = reasonNoFile
				unchecked = append(unchecked, ref)
				continue
			}
			ref.File = optString(files[0].FileRef)
			status, rel, _ := resolveMediaFile(root, files[0].FileRef)
			if status != statusOK {
				ref.Reason = optString(status)
				unchecked = append(unchecked, ref)
				continue
			}
			size, err := readImageSize(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				ref.Reason = reasonNotImage
				unchecked = append(unchecked, ref)
				continue
			}
			if !ref.Crop.within(size) {
				ref.Image = &size
				outside = append(outside, ref)
			}
		}
	}
	return outside, unchecked
}

// within reports whether c lies inside an image of the given size. A width
// or height not given runs to the image's edge from LEFT or TOP.
func (c cropRegion) within(size imageSize) bool {
	width, height := int(c.Width), int(c.Height)
	if width == 0 {
		width = size.Width - c.Left
	}
	if height == 0 {
		height = size.Height - c.Top
	}
	return c.Left >= 0 && c.Top >= 0 && width > 0 && height > 0 &&
		c.Left+width <= size.Width && c.Top+height <= size.Height
}

func (c cropRegion) String() string {
	s := fmt.Sprintf("left %d top %d", c.Left, c.Top)
	if c.Width != 0 {
		s += fmt.Sprintf(" width %d", c.Width)
	}
	if c.Height != 0 {
		s += fmt.Sprintf(" height %d", c.Height)
	}
	return s
}

// readImageSize is the pixel size of the PNG, JPEG or GIF image at p.
func readImageSize(p string) (imageSize, error) {
	f, err := os.Open(p)
	if err != nil {
		return imageSize{}, err
	}
	defer f.Close()
	config, _, err := image.DecodeConfig(f)
	if err != nil {
		return imageSize{}, err
	}
	return imageSize{Width: config.Width, Height: config.Height}, nil
}
