package bundle

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/filstawski/deployer/internal/domain"
)

// SelectZip lists the files to upload from a zip archive, which is not
// unpacked for it. A folder around everything, as most programs add it, is left
// out of the paths. So are files that only make sense on a computer.
func SelectZip(file string) (Selection, error) {
	name := filepath.Base(file)
	archive, err := zip.OpenReader(file)
	if err != nil {
		return Selection{}, domain.Errorf(domain.CodeClient, "%s can't be read as a zip file: %v", name, err)
	}
	defer archive.Close()

	s := selector{seen: map[string]bool{}}
	for i, e := range archive.File {
		if e.FileInfo().IsDir() {
			continue
		}
		p := zipPath(e)
		if !safe(p) {
			return Selection{}, domain.Errorf(domain.CodeClient, "%s contains the unsafe path %q", name, e.Name)
		}
		if s.seen[p] || strings.HasPrefix(p, "__MACOSX/") || s.leaveOut(p) {
			continue
		}
		s.seen[p] = true
		if err := s.addEntry(file, i, p, e); err != nil {
			return Selection{}, err
		}
	}
	if len(s.Files) == 0 {
		return Selection{}, domain.Errorf(domain.CodeClient, "%s holds no files", name)
	}
	if around := commonFolder(s.Files); around != "" {
		for i := range s.Files {
			s.Files[i].Path = strings.TrimPrefix(s.Files[i].Path, around)
		}
		for _, names := range [][]string{s.Secrets, s.Links} {
			for i := range names {
				names[i] = strings.TrimPrefix(names[i], around)
			}
		}
	}
	slices.SortFunc(s.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	for _, f := range s.Files {
		s.Size += f.Size
	}
	return s.Selection, nil
}

// addEntry selects entry i of a zip archive.
func (s *selector) addEntry(file string, i int, p string, e *zip.File) error {
	name := filepath.Base(file)
	switch {
	case e.Flags&1 != 0:
		return domain.Errorf(domain.CodeClient, "%s is protected with a password", name).WithHint("create a zip file without one")
	case e.Method != zip.Store && e.Method != zip.Deflate:
		// Such as Deflate64, which Windows uses for files over 2 GB.
		return domain.Errorf(domain.CodeClient, "%s in %s is compressed in a way that isn't supported", p, name).
			WithHint("unpack it, and deploy the folder instead")
	}
	f := File{
		Path: p, From: file, Entry: i + 1, Size: int64(e.UncompressedSize64), Version: int64(e.CRC32),
		// Programs on Windows don't record this. Do as add does there.
		Executable: e.Mode()&0o111 != 0 || !fromUnix(e),
	}
	switch mode := e.Mode(); {
	case mode&fs.ModeSymlink != 0:
		r, err := e.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		target, err := io.ReadAll(io.LimitReader(r, 4096))
		if err != nil {
			return fmt.Errorf("read %s in %s: %w", p, name, err)
		}
		if !LinkStaysInside(p, string(target)) {
			s.Links = append(s.Links, p)
			return nil
		}
		f = File{Path: p, Link: string(target)}
	case !mode.IsRegular():
		return nil
	}
	return s.take(f)
}

// fromUnix reports whether the program that made an entry knew about
// permissions: one for Unix or for a Mac.
func fromUnix(e *zip.File) bool {
	system := e.CreatorVersion >> 8
	return system == 3 || system == 19
}

// zipPath returns the path of an entry. Older programs for Windows write
// backslashes, and names in the letters of the IBM PC.
func zipPath(e *zip.File) string {
	name := e.Name
	if !utf8.ValidString(name) {
		letters := []rune(codePage437)
		var b strings.Builder
		for _, c := range []byte(name) {
			if c < 128 {
				b.WriteByte(c)
			} else {
				b.WriteRune(letters[c-128])
			}
		}
		name = b.String()
	}
	if !fromUnix(e) {
		name = strings.ReplaceAll(name, `\`, "/")
	}
	return path.Clean(name)
}

// codePage437 has the letters for the bytes from 128 to 255.
const codePage437 = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0"

// commonFolder returns the folder that holds all files, with a slash at the
// end, or "".
func commonFolder(files []File) string {
	first, _, ok := strings.Cut(files[0].Path, "/")
	for _, f := range files {
		if !ok || !strings.HasPrefix(f.Path, first+"/") {
			return ""
		}
	}
	return first + "/"
}
