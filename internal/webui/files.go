package webui

import (
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/filstawski/deployer/internal/domain"
)

// File is an entry of a page of files.
type File struct {
	Path string // Below the page, with forward slashes.
	Size int64
}

// kind says how the page presents a type of file.
type kind struct {
	// group is what files of this kind are counted as.
	group string
	// show is the element that presents it: video, image, audio, or none.
	show string
	// opens is set for types that browsers open instead of saving.
	opens bool
}

// kinds are the types of files a page lists, by extension. They are what
// people send each other. Source code and configuration are missing on purpose:
// somebody who deploys a program by mistake must not publish it file by file.
var kinds = func() map[string]kind {
	all := map[string]kind{}
	add := func(k kind, extensions string) {
		for _, e := range strings.Fields(extensions) {
			all["."+e] = k
		}
	}
	add(kind{"video", "video", false}, "mp4 m4v mov webm ogv")
	add(kind{"video", "", false}, "mkv avi wmv mpg mpeg mts m2ts mxf 3gp")
	add(kind{"image", "image", true}, "jpg jpeg png gif webp avif svg bmp")
	add(kind{"image", "", false}, "heic heif tif tiff psd ai eps raw dng cr2 cr3 nef arw")
	add(kind{"audio file", "audio", false}, "mp3 m4a aac wav ogg oga opus flac")
	add(kind{"audio file", "", false}, "aif aiff wma mid midi")
	add(kind{"file", "", true}, "pdf txt")
	add(kind{"file", "", false}, `doc docx xls xlsx ppt pptx odt ods odp pages numbers rtf csv epub ics vcf
		zip 7z rar tar gz tgz dmg iso ttf otf woff woff2 srt vtt sketch fig indd idml xd afdesign afphoto afpub
		obj stl glb gltf fbx usdz blend step`)
	return all
}()

// Lists reports whether a page of files can list a file, going by its name.
func Lists(name string) bool {
	_, ok := kinds[strings.ToLower(path.Ext(name))]
	return ok
}

// previewed is how many videos and audio files a page looks into before they
// are played, to show a picture and the length.
const previewed = 30

var (
	//go:embed assets/files.html
	filesHTML string
	//go:embed assets/files.css
	filesCSS string

	filesPage  = template.Must(template.New("files").Parse(filesHTML + footerHTML))
	filesStyle = headlineFace + template.CSS(baseCSS+filesCSS)
)

type listed struct {
	kind
	Name, Size, Preload string
	URL                 template.URL
}

// Show and Opens make the kind available to the template.
func (l listed) Show() string { return l.show }
func (l listed) Opens() bool  { return l.opens }

type listedFolder struct {
	Name        string
	Media, Rows []listed
}

// RenderFiles writes a page called title that shows files and offers them for
// download. All of them must be of a kind that Lists accepts. The page is
// deployed next to them.
func RenderFiles(w io.Writer, title string, files []File) error {
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b File) int {
		return cmp.Or(compareNatural(path.Dir(a.Path), path.Dir(b.Path)), compareNatural(a.Path, b.Path))
	})
	var folders []*listedFolder
	counts, size, players := map[string]int{}, int64(0), 0
	for _, f := range files {
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		if len(folders) == 0 || folders[len(folders)-1].Name != dir {
			folders = append(folders, &listedFolder{Name: dir})
		}
		folder := folders[len(folders)-1]
		l := listed{kind: kinds[strings.ToLower(path.Ext(f.Path))], Name: path.Base(f.Path), Size: domain.FormatSize(f.Size), Preload: "none"}
		if l.show == "video" || l.show == "audio" {
			if players++; players <= previewed {
				l.Preload = "metadata"
			}
		}
		parts := strings.Split(f.Path, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		l.URL = template.URL("./" + strings.Join(parts, "/"))
		if l.show == "video" || l.show == "image" {
			folder.Media = append(folder.Media, l)
		} else {
			folder.Rows = append(folder.Rows, l)
		}
		counts[l.group]++
		size += f.Size
	}
	var summary []string
	for _, group := range []string{"video", "image", "audio file", "file"} {
		switch n := counts[group]; {
		case n == 1:
			summary = append(summary, "1 "+group)
		case n > 1:
			summary = append(summary, fmt.Sprintf("%d %ss", n, group))
		}
	}
	return filesPage.Execute(w, struct {
		Title, Summary string
		ASCII          bool // The headline font has all letters of the title.
		Folders        []*listedFolder
		Favicon        template.URL
		Style          template.CSS
	}{
		title, strings.Join(append(summary, domain.FormatSize(size)), ", "),
		!strings.ContainsFunc(title, func(r rune) bool { return r > unicode.MaxASCII }),
		folders, template.URL(Favicon(StateRunning)), filesStyle,
	})
}

// compareNatural orders names as people do: without regard to case, and with 2
// before 10.
func compareNatural(a, b string) int {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	number := func(s []rune) (digits, rest []rune) {
		n := 0
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		return []rune(strings.TrimLeft(string(s[:n]), "0")), s[n:]
	}
	isDigit := func(s []rune) bool { return s[0] >= '0' && s[0] <= '9' }
	for len(x) > 0 && len(y) > 0 {
		if isDigit(x) && isDigit(y) {
			var n, m []rune
			n, x = number(x)
			m, y = number(y)
			if c := cmp.Or(cmp.Compare(len(n), len(m)), slices.Compare(n, m)); c != 0 {
				return c
			}
			continue
		}
		if x[0] != y[0] {
			return cmp.Compare(x[0], y[0])
		}
		x, y = x[1:], y[1:]
	}
	return cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(a, b))
}
