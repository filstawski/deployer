package webui

import (
	"slices"
	"strings"
	"testing"
)

func renderFiles(t *testing.T, title string, files ...File) string {
	t.Helper()
	var b strings.Builder
	if err := RenderFiles(&b, title, files); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRenderFiles(t *testing.T) {
	html := renderFiles(t, "Launch",
		File{"clip 10.mp4", 2 << 30}, File{"clip 2.mp4", 3 << 20}, File{"song.mp3", 1}, File{"photo.JPG", 1024},
		File{"raw/50% #1?.mov", 1}, File{"brief.pdf", 1}, File{"assets.zip", 1}, File{"old.avi", 1})
	for _, want := range []string{
		"<title>Launch</title>", "<h1>Launch</h1>", "4 videos, 1 image, 1 audio file, 2 files, 2 GB",
		`<video controls playsinline preload="metadata" src="./clip%202.mp4#t=0.001" aria-label="clip 2.mp4">`,
		`<img loading="lazy" decoding="async" src="./photo.JPG" alt="photo.JPG">`, `<audio controls preload="metadata" src="./song.mp3"`,
		"<h2>raw</h2>", `src="./raw/50%25%20%231%3F.mov#t=0.001"`, `href="./raw/50%25%20%231%3F.mov" download aria-label="Download 50% #1?.mov"`,
		`<a href="./brief.pdf">brief.pdf</a> <small>1 byte</small>`, `<p>assets.zip <small>`, `<p>old.avi <small>`,
		"Made with Deployer", repo,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Index(html, "clip 2.mp4") > strings.Index(html, "clip 10.mp4") {
		t.Error("clip 10 comes before clip 2")
	}
	for _, bad := range []string{"<script", "ZgotmplZ", "http://"} {
		if strings.Contains(html, bad) {
			t.Errorf("the page contains %q", bad)
		}
	}
	if t.Failed() {
		t.Log(html[strings.Index(html, "<main>"):])
	}
}

func TestRenderFilesEscapes(t *testing.T) {
	html := renderFiles(t, `<script>alert(1)</script>`, File{`"><script>x</script>.mp4`, 1}, File{"javascript:alert(1).png", 1})
	if strings.Contains(html, "<script") || !strings.Contains(html, `src="./javascript:alert%281%29.png"`) && !strings.Contains(html, `src="./javascript:alert(1).png"`) {
		t.Fatalf("unsafe page: %s", html[strings.Index(html, "<main>"):])
	}
	if html = renderFiles(t, "Überblick", File{"a.mp4", 1}); !strings.Contains(html, `<h1 class="plain">Überblick</h1>`) {
		t.Error("a title with other letters uses a font that lacks them")
	}
}

func TestRenderFilesLooksIntoFewVideos(t *testing.T) {
	files := make([]File, previewed+5)
	for i := range files {
		files[i] = File{strings.Repeat("a", i+1) + ".mp4", 1}
	}
	html := renderFiles(t, "Many", files...)
	if n := strings.Count(html, `preload="metadata"`); n != previewed {
		t.Errorf("%d videos are loaded at once", n)
	}
	if n := strings.Count(html, `preload="none"`); n != 5 {
		t.Errorf("%d videos wait", n)
	}
}

func TestLists(t *testing.T) {
	for name, want := range map[string]bool{
		"a.mp4": true, "B.MOV": true, "x/y.pdf": true, "a.tar.gz": true,
		"main.go": false, "Dockerfile": false, "server.key": false, "id_rsa": false, "config.json": false, "a.html": false, ".mp4x": false, ".env": false,
	} {
		if Lists(name) != want {
			t.Errorf("Lists(%q) = %v", name, !want)
		}
	}
}

func TestCompareNatural(t *testing.T) {
	want := []string{"1.mp4", "2.mp4", "10.mp4", "Clip 9b", "clip 09c", "clip 10", "clips", "zoo"}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, compareNatural)
	if !slices.Equal(got, want) {
		t.Errorf("sorted %q", got)
	}
}
