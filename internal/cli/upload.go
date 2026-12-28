package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/filstawski/deployer/internal/bundle"
	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/secretfile"
	"github.com/filstawski/deployer/internal/version"
)

// sendFolder uploads a folder for the next request to deploy, and reports the
// progress to w. An upload that was interrupted is continued.
func (a *app) sendFolder(ctx context.Context, c *client.Client, project string, f *folder, limits domain.UploadLimits, w *work) (domain.Upload, error) {
	archive := client.Archive{Files: len(f.archive), Pack: func(to io.Writer, packed func(int64)) error {
		return bundle.Pack(to, f.archive, packed)
	}}
	for _, file := range f.archive {
		archive.Size += file.Size
	}
	size := domain.FormatSize(f.size)
	w.step("upload", "Uploading "+size, "Uploaded "+size)

	// A small folder is sent again as quickly as it is continued.
	large := archive.Size > limits.PieceSize
	var u domain.Upload
	var err error
	key := strings.Join([]string{c.BaseURL(), project, version.Version, bundle.Fingerprint(f.archive)}, " ")
	if large {
		u, err = a.unfinishedUpload(ctx, c, project, key)
	}
	if err == nil && u.ID == "" {
		if u, err = c.StartUpload(ctx, project, archive); err == nil && large {
			a.rememberUpload(key, u.ID)
		}
	}
	if err != nil || u.Complete() {
		return u, err
	}
	err = c.SendUpload(ctx, project, u, limits.PieceSize, archive, w.sending(archive.Size))
	if err == nil {
		if large {
			w.step("unpack", "Unpacking it on the server", "")
		}
		u, err = c.CompleteUpload(ctx, project, u.ID)
	}
	if large && (errors.Is(err, context.Canceled) || domain.CodeOf(err) == domain.CodeUnavailable) {
		err = asError(err).WithHint("run the same command again within %s to continue where it stopped", domain.FormatDuration(domain.UploadLifetime))
	}
	return u, err
}

// sending shows how much of an upload was sent. Where nothing moves, it says so
// now and then, because a large upload can take hours.
func (w *work) sending(total int64) client.UploadEvents {
	if w.live == nil && w.w == nil || total <= 0 {
		return client.UploadEvents{}
	}
	pause := 100 * time.Millisecond // A rate people can read.
	show := func(text string, part float64) { w.live.Detail(text, part) }
	if w.live == nil {
		pause = 30 * time.Second
		show = func(text string, _ float64) { fmt.Fprintf(w.w, "Uploading: %s\n", text) }
	}
	var mu sync.Mutex
	var began, last time.Time
	var first, sent int64
	lost := false
	return client.UploadEvents{
		Sent: func(n int64) {
			mu.Lock()
			defer mu.Unlock()
			now := time.Now()
			if began.IsZero() { // What an earlier attempt sent says nothing about the speed.
				began, first = now, n
				if w.live == nil {
					last = now
				}
			}
			sent, lost = n, false
			if now.Sub(last) < pause && (n < total || w.live == nil) {
				return
			}
			last = now
			text := domain.FormatSize(n) + " of " + domain.FormatSize(total)
			if took := now.Sub(began); took > 5*time.Second && n > first {
				if left := time.Duration(float64(took) * float64(total-n) / float64(n-first)); left > time.Minute {
					text += ", " + domain.FormatDuration(left) + " left"
				}
			}
			show(text, min(float64(n)/float64(total), 1))
		},
		Lost: func(error) {
			mu.Lock()
			defer mu.Unlock()
			if !lost {
				lost = true
				show("connection lost, trying again", min(float64(sent)/float64(total), 1))
			}
		},
	}
}

// startedUpload remembers an upload until it is deployed, so that running a
// command again continues it.
type startedUpload struct {
	Key    string `json:"key"` // A hash of the server, the project, and the files.
	Upload string `json:"upload"`
}

// maxStartedUploads bounds the file; the oldest are forgotten first.
const maxStartedUploads = 20

func (e Env) uploadsPath() string { return filepath.Join(e.ConfigDir, "uploads.json") }

func (a *app) startedUploads() []startedUpload {
	var known []startedUpload
	if data, err := os.ReadFile(a.env.uploadsPath()); err == nil {
		json.Unmarshal(data, &known)
	}
	return known
}

func uploadKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (a *app) rememberUpload(key, id string) {
	key = uploadKey(key)
	known := slices.DeleteFunc(a.startedUploads(), func(u startedUpload) bool { return u.Key == key })
	known = append(known, startedUpload{key, id})
	known = known[max(0, len(known)-maxStartedUploads):]
	// If this fails, the upload can't be continued, which isn't worth a warning.
	if data, err := json.MarshalIndent(known, "", "  "); err == nil {
		secretfile.Replace(a.env.uploadsPath(), string(data))
	}
}

// unfinishedUpload returns the upload of the same files that was started
// before, if the server still has it.
func (a *app) unfinishedUpload(ctx context.Context, c *client.Client, project, key string) (domain.Upload, error) {
	key = uploadKey(key)
	known := a.startedUploads()
	i := slices.IndexFunc(known, func(u startedUpload) bool { return u.Key == key })
	if i < 0 {
		return domain.Upload{}, nil
	}
	u, err := c.GetUpload(ctx, project, known[i].Upload)
	if domain.CodeOf(err) == domain.CodeNotFound {
		return domain.Upload{}, nil
	}
	return u, err
}
