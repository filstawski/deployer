// Package bundle packs a folder into the archive the CLI uploads, and unpacks
// it on the server.
//
// An archive is a gzip-compressed tar file. The server doesn't trust one,
// whoever sent it: Unpack accepts only plain files, folders, and links that
// stay inside, and no more of them than were announced.
package bundle

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/filstawski/deployer/internal/domain"
)

// An archive takes a little more than the content of its files.
const (
	maxHeader = 4 << 10 // For each file, with its padding and a long name.
	tarEnd    = 64 << 10
)

// MaxPacked is the largest size of an archive of the given files. Content that
// is compressed already, such as a video, grows slightly when it is packed.
func MaxPacked(files int, size int64) int64 {
	plain := size + int64(files)*maxHeader + tarEnd
	return plain + plain/1000 + tarEnd
}

// Info describes the content of an archive.
type Info struct {
	// Digest identifies the content. Two archives of the same files have the
	// same digest, however and whenever they were packed.
	Digest string
	Files  int
	Size   int64 // Bytes of all files.
}

// File is a file to pack.
type File struct {
	// Path is its place in the archive, with forward slashes.
	Path string
	// From is the file on disk to read, or a zip archive if Entry is set. Data
	// is used if it is empty.
	From string
	// Entry is the position of the file in the zip archive, starting at 1.
	Entry int
	Data  []byte
	// Link is the target of a symbolic link, which has no content.
	Link       string
	Executable bool
	Size       int64
	// Version tells apart what a file held at different times: when it was
	// changed, or its checksum in a zip archive.
	Version int64
}

// Fingerprint tells whether Pack would write the same archive as before,
// without reading the files.
func Fingerprint(files []File) string {
	sum := sha256.New()
	for _, f := range files {
		fmt.Fprintf(sum, "%q %q %t %d %d %x\n", f.Path, f.Link, f.Executable, f.Size, f.Version, f.Data)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// Pack writes files to w as an archive. The same files make the same archive.
// packed, if set, is called with the number of content bytes packed so far.
func Pack(w io.Writer, files []File, packed func(int64)) error {
	compressed := gzip.NewWriter(w)
	p := &packer{archive: tar.NewWriter(compressed), packed: packed}
	defer p.closeZip()
	for _, f := range files {
		if err := p.add(f); err != nil {
			return err
		}
	}
	if err := p.archive.Close(); err != nil {
		return err
	}
	return compressed.Close()
}

type packer struct {
	archive *tar.Writer
	total   int64
	packed  func(int64)
	zip     *zip.ReadCloser // The zip archive last read from, called zipName.
	zipName string
}

func (p *packer) add(f File) error {
	h := &tar.Header{Typeflag: tar.TypeReg, Name: f.Path, Mode: 0o644, Size: f.Size, Format: tar.FormatPAX}
	if f.Executable {
		h.Mode = 0o755
	}
	if f.Link != "" {
		h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, f.Link, 0
		return p.archive.WriteHeader(h)
	}
	content, err := p.open(f)
	if err != nil {
		return err
	}
	defer content.Close()
	if f.From == "" {
		h.Size = int64(len(f.Data))
	}
	if err := p.archive.WriteHeader(h); err != nil {
		return err
	}
	n, err := io.Copy(p.archive, &counted{content, p})
	switch {
	case errors.Is(err, zip.ErrChecksum):
		return domain.Errorf(domain.CodeClient, "%s in %s is damaged", f.Path, filepath.Base(f.From)).WithHint("create the zip file again")
	// The size was promised in the header, so a file that changes meanwhile
	// can't be packed.
	case errors.Is(err, tar.ErrWriteTooLong) || err == nil && n != h.Size:
		return changed(f)
	}
	return err
}

func (p *packer) open(f File) (io.ReadCloser, error) {
	switch {
	case f.From == "":
		return io.NopCloser(bytes.NewReader(f.Data)), nil
	case f.Entry == 0:
		return os.Open(f.From)
	}
	if p.zipName != f.From {
		p.closeZip()
		archive, err := zip.OpenReader(f.From)
		if err != nil {
			return nil, err
		}
		p.zip, p.zipName = archive, f.From
	}
	if f.Entry > len(p.zip.File) || int64(p.zip.File[f.Entry-1].CRC32) != f.Version {
		return nil, changed(f)
	}
	return p.zip.File[f.Entry-1].Open()
}

// Read returns the content of a small file, such as a recipe.
func Read(f File) ([]byte, error) {
	var p packer
	defer p.closeZip()
	content, err := p.open(f)
	if err != nil {
		return nil, err
	}
	defer content.Close()
	return io.ReadAll(io.LimitReader(content, 1<<20))
}

func (p *packer) closeZip() {
	if p.zip != nil {
		p.zip.Close()
	}
}

func changed(f File) error {
	return domain.Errorf(domain.CodeClient, "%s changed while it was being packed", f.Path).WithHint("try again once nothing writes to it")
}

// counted reports what is read as packed.
type counted struct {
	r io.Reader
	p *packer
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.p.total += int64(n)
	if c.p.packed != nil {
		c.p.packed(c.p.total)
	}
	return n, err
}

// errTooMuch ends reading an archive that unpacks to more than is allowed.
var errTooMuch = errors.New("too much content")

// Unpack writes the content of an archive to dir, which must exist and be
// empty. It stops at more than the given number of files and bytes.
func Unpack(r io.Reader, dir string, files int, size int64) (Info, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Info{}, err
	}
	defer root.Close()
	info, err := unpack(r, root, files, size)
	var disk *fs.PathError
	switch _, known := domain.AsError(err); {
	case err == nil, known:
		return info, err
	case errors.Is(err, errTooMuch):
		return info, invalid("the archive holds more than the %d files and %s that were announced", files, domain.FormatSize(size))
	case errors.As(err, &disk): // Not the archive's fault.
		return info, err
	}
	return info, invalid("the upload is not a complete .tar.gz archive")
}

func unpack(r io.Reader, root *os.Root, files int, size int64) (Info, error) {
	compressed, err := gzip.NewReader(r)
	if err != nil {
		return Info{}, err
	}
	// Bounds what is unpacked, whatever the archive claims to contain.
	archive := tar.NewReader(&limited{r: compressed, left: size + int64(files)*maxHeader + tarEnd})
	var info Info
	var entries []string
	seen := map[string]bool{}
	for {
		h, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return info, err
		}
		if h.Typeflag == tar.TypeXGlobalHeader { // Written by git archive.
			continue
		}
		name := path.Clean(h.Name)
		if !safe(name) {
			return info, invalid("the archive contains the unsafe path %q", h.Name)
		}
		if h.Typeflag == tar.TypeDir {
			if name != "." {
				if err := root.MkdirAll(name, 0o755); err != nil {
					return info, unusable(name, err)
				}
			}
			continue
		}
		if name == "." || seen[name] {
			return info, invalid("the archive contains %q more than once", h.Name)
		}
		seen[name] = true
		if info.Files++; info.Files > files {
			return info, errTooMuch
		}
		// A sparse file can claim a size the archive doesn't contain.
		if h.Size < 0 || h.Size > size-info.Size {
			return info, errTooMuch
		}
		var kind, content string
		switch h.Typeflag {
		case tar.TypeReg:
			kind = "file"
			if h.Mode&0o111 != 0 {
				kind = "executable"
			}
			content, err = writeFile(root, name, h, archive)
		case tar.TypeSymlink:
			kind, content = "link", h.Linkname
			err = writeLink(root, name, h.Linkname)
		default:
			err = invalid("%s is neither a file, a folder, nor a symbolic link", name)
		}
		if err != nil {
			return info, err
		}
		info.Size += h.Size
		entries = append(entries, fmt.Sprintf("%q %s %q\n", name, kind, content))
	}
	if info.Files == 0 {
		return info, invalid("the folder is empty")
	}
	slices.Sort(entries)
	sum := sha256.New()
	for _, e := range entries {
		io.WriteString(sum, e)
	}
	info.Digest = hex.EncodeToString(sum.Sum(nil))
	return info, nil
}

// writeFile stores a file and returns the hash of its content.
func writeFile(root *os.Root, name string, h *tar.Header, content io.Reader) (string, error) {
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return "", unusable(name, err)
	}
	mode := fs.FileMode(0o644)
	if h.Mode&0o111 != 0 {
		mode = 0o755
	}
	// The file must be new, so nothing is written through a link.
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return "", unusable(name, err)
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(sum, f), content)
	return hex.EncodeToString(sum.Sum(nil)), errors.Join(err, f.Close())
}

func writeLink(root *os.Root, name, target string) error {
	if !LinkStaysInside(name, target) {
		return invalid("the link %s points outside the folder", name)
	}
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return unusable(name, err)
	}
	if err := root.Symlink(target, name); err != nil {
		return unusable(name, err)
	}
	return nil
}

// LinkStaysInside reports whether a symbolic link at name, a path in the
// folder, leads to a place in the folder.
func LinkStaysInside(name, target string) bool {
	return target != "" && !path.IsAbs(target) && !filepath.IsAbs(target) && safe(path.Join(path.Dir(name), target))
}

func safe(name string) bool {
	return fs.ValidPath(name) && filepath.IsLocal(filepath.FromSlash(name)) && !strings.ContainsRune(name, 0)
}

// unusable explains why a path from the archive can't be created. A full disk
// or missing permission is the server's problem. The rest are contradictions
// in the archive, such as a file inside another file or behind a link.
func unusable(name string, err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, fs.ErrPermission) {
		return err
	}
	return invalid("the archive can't be unpacked: %s conflicts with another path in it, or its name is too long", name)
}

func invalid(format string, args ...any) error {
	return domain.Errorf(domain.CodeInvalidInput, format, args...)
}

type limited struct {
	r    io.Reader
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errTooMuch
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}
