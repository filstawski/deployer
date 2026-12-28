package bundle

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/filstawski/deployer/internal/domain"
)

// makeZip writes a zip file. edit can change the header of every entry.
func makeZip(t *testing.T, edit func(*zip.FileHeader), files ...File) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.Path, Method: zip.Deflate}
		h.SetMode(0o644)
		content := f.Data
		if f.Executable {
			h.SetMode(0o755)
		}
		if f.Link != "" {
			h.SetMode(fs.ModeSymlink | 0o777)
			content = []byte(f.Link)
		}
		if edit != nil {
			edit(h)
		}
		e, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		e.Write(content)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "videos.zip")
	if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func names(files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

func TestSelectZip(t *testing.T) {
	file := makeZip(t, nil,
		File{Path: "videos/"},
		File{Path: "videos/two.mp4", Data: []byte("22")},
		File{Path: "videos/one.mp4", Data: []byte("1")},
		File{Path: "videos/run.sh", Data: []byte("#!"), Executable: true},
		File{Path: "videos/again.mp4", Link: "one.mp4"},
		File{Path: "videos/out.mp4", Link: "../../secret"},
		File{Path: "videos/.env", Data: []byte("SECRET=1")},
		File{Path: "videos/.DS_Store", Data: []byte("x")},
		File{Path: "__MACOSX/videos/._one.mp4", Data: []byte("x")},
	)
	s, err := SelectZip(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"again.mp4", "one.mp4", "run.sh", "two.mp4"}; !slices.Equal(names(s.Files), want) || s.Size != 5 {
		t.Fatalf("selected %v, %d bytes", names(s.Files), s.Size)
	}
	if !slices.Equal(s.Secrets, []string{".env"}) || !slices.Equal(s.Links, []string{"out.mp4"}) {
		t.Fatalf("left out %v %v", s.Secrets, s.Links)
	}

	// It is packed as if it had been unpacked first.
	var fromZip, fromDisk bytes.Buffer
	if err := Pack(&fromZip, s.Files, nil); err != nil {
		t.Fatal(err)
	}
	if err := Pack(&fromDisk, []File{
		{Path: "again.mp4", Link: "one.mp4"}, {Path: "one.mp4", Data: []byte("1")},
		{Path: "run.sh", Data: []byte("#!"), Executable: true}, {Path: "two.mp4", Data: []byte("22")},
	}, nil); err != nil || !bytes.Equal(fromZip.Bytes(), fromDisk.Bytes()) {
		t.Fatalf("packed differently: %v", err)
	}
	if b, err := Read(s.Files[1]); err != nil || string(b) != "1" {
		t.Fatalf("read %q %v", b, err)
	}

	// Another zip file at the same place is not mistaken for this one.
	other, err := os.ReadFile(makeZip(t, nil, File{Path: "one.mp4", Data: []byte("other")}))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, other, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Pack(&fromZip, s.Files, nil); err == nil || !strings.Contains(err.Error(), "changed while") {
		t.Fatalf("replaced zip file: %v", err)
	}
}

func TestSelectZipKeepsFoldersApart(t *testing.T) {
	s, err := SelectZip(makeZip(t, nil, File{Path: "a/1.mp4"}, File{Path: "b/1.mp4"}))
	if err != nil || !slices.Equal(names(s.Files), []string{"a/1.mp4", "b/1.mp4"}) {
		t.Fatalf("%v %v", names(s.Files), err)
	}
}

// Windows' own zip files have old-fashioned names, and don't know permissions.
func TestSelectZipFromWindows(t *testing.T) {
	s, err := SelectZip(makeZip(t, func(h *zip.FileHeader) {
		h.CreatorVersion, h.ExternalAttrs, h.NonUTF8 = 0, 0, true
	}, File{Path: "Filme\\\x9aberblick.mp4", Data: []byte("1")}, File{Path: "Filme\\Stra\xe1e.mp4"}))
	if err != nil || !slices.Equal(names(s.Files), []string{"Straße.mp4", "Überblick.mp4"}) || !s.Files[0].Executable {
		t.Fatalf("%v %v", names(s.Files), err)
	}
}

func TestSelectZipRefuses(t *testing.T) {
	text := filepath.Join(t.TempDir(), "text.zip")
	if err := os.WriteFile(text, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	one := File{Path: "one.mp4", Data: []byte("1")}
	deflate64 := makeZip(t, nil, one)
	data, _ := os.ReadFile(deflate64)
	for _, signature := range []string{"PK\x01\x02", "PK\x03\x04"} { // The method follows the version and the flags.
		at := bytes.Index(data, []byte(signature)) + 8
		if signature == "PK\x01\x02" {
			at += 2
		}
		data[at] = 9
	}
	os.WriteFile(deflate64, data, 0o644)
	protected := makeZip(t, nil, one)
	data, _ = os.ReadFile(protected)
	data[bytes.Index(data, []byte("PK\x01\x02"))+8] |= 1
	os.WriteFile(protected, data, 0o644)
	damaged := makeZip(t, func(h *zip.FileHeader) { h.Method = zip.Store }, File{Path: "one.mp4", Data: []byte("content")})
	data, _ = os.ReadFile(damaged)
	data[bytes.Index(data, []byte("content"))] = 'C'
	os.WriteFile(damaged, data, 0o644)

	for file, want := range map[string]string{
		text:      "can't be read as a zip file",
		protected: "protected with a password",
		deflate64: "compressed in a way that isn't supported",
		makeZip(t, nil, File{Path: "../one.mp4"}):        "unsafe path",
		makeZip(t, nil, File{Path: ".DS_Store"}):         "holds no files",
		filepath.Join(filepath.Dir(text), "missing.zip"): "can't be read",
	} {
		if _, err := SelectZip(file); domain.CodeOf(err) != domain.CodeClient || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	s, err := SelectZip(damaged)
	if err != nil {
		t.Fatal(err)
	}
	if err := Pack(&bytes.Buffer{}, s.Files, nil); err == nil || !strings.Contains(err.Error(), "is damaged") {
		t.Errorf("damaged: %v", err)
	}
}
