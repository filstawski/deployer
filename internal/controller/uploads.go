package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/filstawski/deployer/internal/bundle"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/store"
)

const (
	// maxWaitingUploads bounds how many uploads nobody deploys are kept.
	maxWaitingUploads = 20
	// keepFree is the disk space uploads leave to everything else, such as the
	// database and Docker.
	keepFree = 512 << 20
)

// Every upload has a folder of its own, named after its ID. It holds the
// pieces of the archive, and then the files unpacked from them. Uploads can be
// larger than half of the free disk space, so the two are never there at once.
const (
	piecesFolder  = "pieces"
	contentFolder = "content"
	arriving      = "arriving-" // Prefix of a piece that isn't complete.
)

// UploadLimits returns what an upload may hold.
func (c *Controller) UploadLimits() domain.UploadLimits {
	return domain.UploadLimits{MaxSize: int64(c.cfg.Deployments.MaxUploadMB) << 20, MaxFiles: domain.MaxUploadFiles, PieceSize: domain.UploadPieceSize}
}

// CreateUpload announces a folder. It fails if the server has no room for it.
func (c *Controller) CreateUpload(ctx context.Context, actor string, project domain.Project, req domain.CreateUploadRequest) (domain.Upload, error) {
	var u domain.Upload
	limits := c.UploadLimits()
	switch {
	case req.Files < 1 || req.Size < 0:
		return u, domain.Errorf(domain.CodeInvalidInput, "announce the number of files and their size in bytes, such as {\"files\": 12, \"size\": 340000}")
	case req.Files > limits.MaxFiles:
		return u, domain.Errorf(domain.CodeInvalidInput, "the folder has %d files; the limit is %d", req.Files, limits.MaxFiles)
	case req.Size > limits.MaxSize:
		return u, domain.Errorf(domain.CodeInvalidInput, "the files are %s; this server takes up to %s", domain.FormatSize(req.Size), domain.FormatSize(limits.MaxSize)).
			WithHint("an administrator can raise deployments.max_upload_mb in server.yaml")
	}
	free, err := c.freeSpace(c.cfg.StateDir)
	if err != nil {
		return u, err
	}
	c.uploadsMu.Lock()
	defer c.uploadsMu.Unlock()
	err = c.store.Tx(ctx, func(tx *store.Tx) error {
		waiting, missing, err := tx.WaitingUploads()
		if err != nil {
			return err
		}
		if waiting >= maxWaitingUploads {
			return domain.Errorf(domain.CodeQuotaExceeded, "%d uploads are waiting to be deployed; try again later", waiting).
				WithHint("an upload that isn't deployed is removed after %s", domain.FormatDuration(domain.UploadLifetime))
		}
		if room := max(free-missing-keepFree, 0); req.Size > room {
			return domain.Errorf(domain.CodeQuotaExceeded, "the server's disk has room for %s, and the files are %s", domain.FormatSize(room), domain.FormatSize(req.Size)).
				WithHint("destroy previews you no longer need, or ask an administrator to free space")
		}
		now := tx.Now()
		u = domain.Upload{
			ID: domain.NewID(domain.PrefixUpload), ProjectID: project.ID, Files: req.Files, Size: req.Size,
			CreatedAt: now, ExpiresAt: now.Add(domain.UploadLifetime),
		}
		if err := tx.InsertUpload(u, actor); err != nil {
			return err
		}
		return tx.Event(actor, "upload.created", u.ID)
	})
	return u, err
}

// GetUpload returns an upload that can still be continued or deployed.
func (c *Controller) GetUpload(ctx context.Context, project domain.Project, id string) (u domain.Upload, err error) {
	err = c.store.Tx(ctx, func(tx *store.Tx) error {
		u, err = tx.WaitingUpload(id, project.ID)
		return err
	})
	return u, err
}

// AddToUpload stores the piece of an archive that starts at offset. A piece
// that arrived before is accepted again, since a client that lost the
// connection can't know.
func (c *Controller) AddToUpload(ctx context.Context, project domain.Project, id string, offset int64, piece io.Reader) (domain.Upload, error) {
	u, err := c.GetUpload(ctx, project, id)
	if err != nil {
		return u, err
	}
	dir := filepath.Join(c.uploadDir(id), piecesFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return u, diskError(err)
	}
	// Received without the lock: a connection can hang for minutes while the
	// client sends the same piece over a new one.
	f, err := os.CreateTemp(dir, arriving+"*")
	if err != nil {
		return u, diskError(err)
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(piece, domain.UploadPieceSize+1))
	if err := errors.Join(err, f.Close()); err != nil {
		var disk *fs.PathError
		if errors.As(err, &disk) {
			return u, diskError(err)
		}
		return u, domain.Errorf(domain.CodeInvalidInput, "the upload was interrupted")
	}
	if n > domain.UploadPieceSize {
		return u, PieceTooLarge()
	}

	m := c.lock(id)
	m.Lock()
	defer m.Unlock()
	if u, err = c.GetUpload(ctx, project, id); err != nil {
		return u, err
	}
	switch {
	case u.Complete() || offset+n <= u.Received:
		return u, nil
	case offset != u.Received:
		return u, domain.Errorf(domain.CodeInvalidState, "the next piece starts at %d, not at %d", u.Received, offset)
	case u.Received+n > bundle.MaxPacked(u.Files, u.Size):
		return u, domain.Errorf(domain.CodeInvalidInput, "the archive is larger than the files that were announced")
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, fmt.Sprintf("%020d", offset))); err != nil {
		return u, err
	}
	u.Received += n
	err = c.store.Tx(ctx, func(tx *store.Tx) error {
		u, err = tx.SaveUpload(u)
		return err
	})
	return u, err
}

// PieceTooLarge is the error for a piece over the limit.
func PieceTooLarge() error {
	return domain.Errorf(domain.CodeInvalidInput, "a piece of an upload can be up to %d MB", domain.UploadPieceSize>>20)
}

// CompleteUpload checks and unpacks an archive whose last piece has arrived.
// An archive that can't be used is deleted. Asking again returns the same
// result, for a client that lost the connection meanwhile.
func (c *Controller) CompleteUpload(ctx context.Context, actor string, project domain.Project, id string) (domain.Upload, error) {
	m := c.lock(id)
	m.Lock()
	defer m.Unlock()
	u, err := c.GetUpload(ctx, project, id)
	if err != nil || u.Complete() {
		return u, err
	}
	ctx = context.WithoutCancel(ctx)
	info, err := c.unpack(u)
	if err != nil {
		err = diskError(err)
		if e := c.store.Tx(ctx, func(tx *store.Tx) error { return tx.DeleteUpload(id) }); e != nil {
			return u, errors.Join(err, e)
		}
		if e := os.RemoveAll(c.uploadDir(id)); e != nil {
			c.log.Warn("remove a failed upload", "upload", id, "error", e)
		}
		return u, err
	}
	u.Digest, u.Files, u.Size = info.Digest, info.Files, info.Size
	err = c.store.Tx(ctx, func(tx *store.Tx) error {
		if u, err = tx.SaveUpload(u); err != nil {
			return err
		}
		return tx.Event(actor, "upload.completed", id)
	})
	return u, err
}

// unpack turns the pieces of an upload into its files. Each piece is deleted
// once it was read.
func (c *Controller) unpack(u domain.Upload) (bundle.Info, error) {
	dir := c.uploadDir(u.ID)
	content := filepath.Join(dir, contentFolder)
	entries, err := os.ReadDir(filepath.Join(dir, piecesFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return bundle.Info{}, err
	}
	archive := &pieces{}
	defer archive.Close()
	for _, e := range entries { // Sorted by name, which is their offset.
		if !strings.HasPrefix(e.Name(), arriving) {
			archive.left = append(archive.left, filepath.Join(dir, piecesFolder, e.Name()))
		}
	}
	if len(archive.left) == 0 {
		return bundle.Info{}, domain.Errorf(domain.CodeInvalidInput, "nothing has been uploaded")
	}
	err = os.Mkdir(content, 0o700)
	if errors.Is(err, fs.ErrExist) { // The first pieces are gone already.
		return bundle.Info{}, domain.Errorf(domain.CodeInvalidState, "the server was restarted while it unpacked the upload").WithHint("upload the folder again")
	}
	if err != nil {
		return bundle.Info{}, err
	}
	info, err := bundle.Unpack(archive, content, u.Files, u.Size)
	if err != nil {
		return info, err
	}
	if err := normalizePermissions(content); err != nil {
		return info, err
	}
	return info, os.RemoveAll(filepath.Join(dir, piecesFolder))
}

// pieces reads files one after another, and deletes each at its end.
type pieces struct {
	left []string
	open *os.File
}

func (p *pieces) Read(b []byte) (int, error) {
	for {
		if p.open == nil {
			if len(p.left) == 0 {
				return 0, io.EOF
			}
			f, err := os.Open(p.left[0])
			if err != nil {
				return 0, err
			}
			p.open, p.left = f, p.left[1:]
		}
		n, err := p.open.Read(b)
		if err != io.EOF {
			return n, err
		}
		name := p.open.Name()
		if err := errors.Join(p.Close(), os.Remove(name)); err != nil {
			return 0, err
		}
	}
}

// Close closes the file that is being read, if any.
func (p *pieces) Close() error {
	if p.open == nil {
		return nil
	}
	f := p.open
	p.open = nil
	return f.Close()
}

// diskError explains a full disk, which can also be filled by something else
// while an upload arrives.
func diskError(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return domain.Errorf(domain.CodeQuotaExceeded, "the server's disk is full").
			WithHint("destroy previews you no longer need, or ask an administrator to free space")
	}
	return err
}

// pruneUploads deletes the files of uploads that were deployed or that nobody
// continued or deployed in time.
func (c *Controller) pruneUploads(ctx context.Context) error {
	c.uploadsMu.Lock()
	defer c.uploadsMu.Unlock()
	needed, err := c.store.NeededUploads(ctx)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(c.uploadsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if needed[e.Name()] {
			continue
		}
		if err := os.RemoveAll(c.uploadDir(e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (c *Controller) uploadsDir() string { return filepath.Join(c.cfg.StateDir, "uploads") }

func (c *Controller) uploadDir(id string) string { return filepath.Join(c.uploadsDir(), id) }

// uploadContent is where the files of a complete upload are.
func (c *Controller) uploadContent(u domain.Upload) string {
	return filepath.Join(c.uploadDir(u.ID), contentFolder)
}

// noRepository explains why nothing can be fetched for a project that only
// takes uploads.
func noRepository(project domain.Project) error {
	return domain.Errorf(domain.CodeInvalidInput, "project %s has no Git repository; its previews are uploaded", project.Name).
		WithHint("upload a folder: deployer deploy %s ./FOLDER", project.Name)
}
