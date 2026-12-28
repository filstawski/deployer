package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/filstawski/deployer/internal/domain"
)

func pack1(t *testing.T, files ...File) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Pack(&b, files, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// raw packs headers as they are, which Pack never would.
func raw(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	zip := gzip.NewWriter(&b)
	w := tar.NewWriter(zip)
	for _, h := range headers {
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		io.CopyN(w, zeros{}, h.Size)
	}
	w.Close()
	zip.Close()
	return b.Bytes()
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestRoundTrip(t *testing.T) {
	src := filepath.Join(t.TempDir(), "run.sh")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []File{
		{Path: "index.html", Data: []byte("<h1>Hi</h1>")},
		{Path: "bin/run.sh", From: src, Size: 10, Executable: true},
	}
	if runtime.GOOS != "windows" { // Where links need a privilege.
		files = append(files, File{Path: "bin/home", Link: "../index.html"})
	}
	data := pack1(t, files...)
	dir := t.TempDir()
	info, err := Unpack(bytes.NewReader(data), dir, plenty, plenty)
	if err != nil {
		t.Fatal(err)
	}
	if info.Files != len(files) || len(info.Digest) != 64 {
		t.Fatalf("info: %+v", info)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "bin", "run.sh")); err != nil || string(b) != "#!/bin/sh\n" {
		t.Fatalf("run.sh: %q %v", b, err)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(filepath.Join(dir, "bin", "run.sh")); st.Mode()&0o100 == 0 {
			t.Fatalf("run.sh lost its mode: %v", st.Mode())
		}
		if b, err := os.ReadFile(filepath.Join(dir, "bin", "home")); err != nil || string(b) != "<h1>Hi</h1>" {
			t.Fatalf("link: %q %v", b, err)
		}
	}
	// What was announced is just enough.
	if again, err := Unpack(bytes.NewReader(data), t.TempDir(), info.Files, info.Size); err != nil || again != info {
		t.Fatalf("again: %+v %v", again, err)
	}
}

// plenty is more than any archive in these tests holds.
const plenty = 1 << 20

func TestDigestIdentifiesContent(t *testing.T) {
	digest := func(files ...File) string {
		t.Helper()
		info, err := Unpack(bytes.NewReader(pack1(t, files...)), t.TempDir(), plenty, plenty)
		if err != nil {
			t.Fatal(err)
		}
		return info.Digest
	}
	a, b := File{Path: "a", Data: []byte("1")}, File{Path: "b", Data: []byte("2")}
	want := digest(a, b)
	if got := digest(b, a); got != want {
		t.Fatal("the order of files changes the digest")
	}
	script := a
	script.Executable = true
	for name, files := range map[string][]File{
		"content": {{Path: "a", Data: []byte("3")}, b},
		"name":    {{Path: "c", Data: []byte("1")}, b},
		"mode":    {script, b},
		"files":   {a},
	} {
		if digest(files...) == want {
			t.Errorf("a different %s has the same digest", name)
		}
	}
}

func TestArchivesOfOtherTools(t *testing.T) {
	// tar -czf - . starts names with "./", and git archive adds a comment.
	data := raw(t,
		tar.Header{Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "abc"}},
		tar.Header{Typeflag: tar.TypeDir, Name: "./"},
		tar.Header{Typeflag: tar.TypeDir, Name: "./css/"},
		tar.Header{Name: "./index.html", Size: 3},
		tar.Header{Name: "./css/site.css", Size: 3},
	)
	dir := t.TempDir()
	if info, err := Unpack(bytes.NewReader(data), dir, plenty, plenty); err != nil || info.Files != 2 || info.Size != 6 {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "css", "site.css")); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsUnsafeArchives(t *testing.T) {
	link := func(name, to string) tar.Header {
		return tar.Header{Typeflag: tar.TypeSymlink, Name: name, Linkname: to}
	}
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"parent":        {raw(t, tar.Header{Name: "../x"}), "unsafe path"},
		"hidden parent": {raw(t, tar.Header{Name: "a/../../x"}), "unsafe path"},
		"absolute":      {raw(t, tar.Header{Name: "/etc/x"}), "unsafe path"},
		"twice":         {raw(t, tar.Header{Name: "a"}, tar.Header{Name: "./a"}), "more than once"},
		"root":          {raw(t, tar.Header{Name: "."}), "more than once"},
		"link out":      {raw(t, link("a", "../x")), "points outside"},
		"absolute link": {raw(t, link("a", "/etc/passwd")), "points outside"},
		"hard link":     {raw(t, tar.Header{Typeflag: tar.TypeLink, Name: "a", Linkname: "b"}), "neither a file"},
		"device":        {raw(t, tar.Header{Typeflag: tar.TypeChar, Name: "a"}), "neither a file"},
		"empty":         {raw(t), "empty"},
		"only folders":  {raw(t, tar.Header{Typeflag: tar.TypeDir, Name: "a"}), "empty"},
		"not gzip":      {[]byte("hello"), "not a complete"},
		"nothing":       {nil, "not a complete"},
		"cut off":       {pack1(t, File{Path: "a", Data: []byte(strings.Repeat("x", 100))})[:40], "not a complete"},
	} {
		_, err := Unpack(bytes.NewReader(tc.data), t.TempDir(), plenty, plenty)
		if e, ok := domain.AsError(err); !ok || e.Code != domain.CodeInvalidInput || !strings.Contains(e.Message, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Paths can contradict each other in ways only the file system notices.
func TestNothingIsWrittenThroughLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege")
	}
	outside := t.TempDir()
	dir := filepath.Join(outside, "in")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Each link stays inside by its text, but together they lead out.
	data := raw(t,
		tar.Header{Typeflag: tar.TypeDir, Name: "d/e"},
		tar.Header{Typeflag: tar.TypeSymlink, Name: "d/e/up", Linkname: "../.."},
		tar.Header{Typeflag: tar.TypeSymlink, Name: "x", Linkname: "d/e/up/d/.."},
		tar.Header{Typeflag: tar.TypeSymlink, Name: "out", Linkname: "x/../y"},
		tar.Header{Name: "out/escaped", Size: 1},
	)
	if _, err := Unpack(bytes.NewReader(data), dir, plenty, plenty); domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("unpack: %v", err)
	}
	for _, p := range []string{"escaped", "y"} {
		if _, err := os.Lstat(filepath.Join(outside, p)); err == nil {
			t.Fatalf("%s was written outside the folder", p)
		}
	}
	// A file can't be in another file.
	data = raw(t, tar.Header{Name: "a"}, tar.Header{Name: "a/b"})
	if _, err := Unpack(bytes.NewReader(data), t.TempDir(), plenty, plenty); domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("file in a file: %v", err)
	}
}

// Zeros compress a thousandfold: a small upload that would fill the disk.
func TestBoundsContent(t *testing.T) {
	data := pack1(t, File{Path: "a", Data: make([]byte, 1000)}, File{Path: "b", Data: make([]byte, 1000)})
	lies := raw(t, tar.Header{Name: "a", Size: 5 << 20})[:2000] // Its header alone is too much.
	for name, tc := range map[string]struct {
		data  []byte
		files int
		size  int64
	}{
		"files":  {data, 1, 2000},
		"bytes":  {data, 2, 1999},
		"header": {lies, 1, 1 << 20},
	} {
		dir := t.TempDir()
		if _, err := Unpack(bytes.NewReader(tc.data), dir, tc.files, tc.size); domain.CodeOf(err) != domain.CodeInvalidInput || !strings.Contains(err.Error(), "that were announced") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "b")); err == nil {
			t.Errorf("%s: went on after the limit", name)
		}
	}
	// Folders and headers that never end are bounded too.
	many := make([]tar.Header, 200)
	for i := range many {
		many[i] = tar.Header{Typeflag: tar.TypeDir, Name: strings.Repeat("d", 90) + "/" + strings.Repeat("e", i%50+1)}
	}
	if _, err := Unpack(bytes.NewReader(raw(t, many...)), t.TempDir(), 1, 1); err == nil || !strings.Contains(err.Error(), "that were announced") {
		t.Errorf("folders: %v", err)
	}
}

// Videos don't get smaller, so the server must allow archives that are larger
// than their files.
func TestMaxPacked(t *testing.T) {
	noise := make([]byte, 3<<20)
	rand.Read(noise)
	large := []File{{Path: "a.mp4", Data: noise}}
	var small []File
	for i := range 500 {
		small = append(small, File{Path: fmt.Sprintf("%s/%d", strings.Repeat("long/", 40), i), Data: noise[i*100 : i*100+100]})
	}
	for name, files := range map[string][]File{"large": large, "small": small, "empty": {{Path: "a"}}} {
		var size int64
		for _, f := range files {
			size += int64(len(f.Data))
		}
		if n := int64(len(pack1(t, files...))); n > MaxPacked(len(files), size) {
			t.Errorf("%s: %d bytes packed, %d allowed for %d files of %d", name, n, MaxPacked(len(files), size), len(files), size)
		}
	}
}

func TestPackRepeatsAndReports(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(src, make([]byte, 200_000), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []File{{Path: "a", From: src, Size: 200_000, Version: 1}, {Path: "b", Data: []byte("12345"), Size: 5}}
	var one, two bytes.Buffer
	var steps []int64
	if err := Pack(&one, files, func(n int64) { steps = append(steps, n) }); err != nil {
		t.Fatal(err)
	}
	// An upload is continued in the middle of an archive that is packed again.
	if err := Pack(&two, files, nil); err != nil || !bytes.Equal(one.Bytes(), two.Bytes()) {
		t.Fatalf("the same files made another archive: %v", err)
	}
	if len(steps) < 4 || !slices.IsSorted(steps) || steps[len(steps)-1] != 200_005 {
		t.Fatalf("reported %v", steps)
	}
	before := Fingerprint(files)
	for name, change := range map[string]func(){
		"time":    func() { files[0].Version++ },
		"size":    func() { files[0].Size++ },
		"content": func() { files[1].Data = []byte("54321") },
		"name":    func() { files[1].Path = "c" },
	} {
		change()
		if after := Fingerprint(files); after == before {
			t.Errorf("another %s has the same fingerprint", name)
		} else {
			before = after
		}
	}
}

func TestPackNoticesChangingFiles(t *testing.T) {
	src := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(src, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{4, 6} {
		if err := Pack(io.Discard, []File{{Path: "log", From: src, Size: size}}, nil); err == nil || !strings.Contains(err.Error(), "changed while") {
			t.Errorf("size %d: %v", size, err)
		}
	}
}
