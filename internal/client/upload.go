package client

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/filstawski/deployer/internal/domain"
)

// Archive is a folder to upload, packed by package bundle.
type Archive struct {
	Files int
	Size  int64 // Bytes of all files.
	// Pack writes the archive to w, the same one each time. It calls packed
	// with the bytes of files packed so far.
	Pack func(w io.Writer, packed func(int64)) error
}

// UploadEvents report on an upload. Both functions are optional.
type UploadEvents struct {
	// Sent is called with the bytes of files that have been sent so far.
	Sent func(int64)
	// Lost is called when the connection failed, before trying again.
	Lost func(error)
}

// How an upload deals with bad connections. They are variables for tests.
var (
	// stalled is how long nothing may move until the connection counts as
	// lost. Without it, a computer that changed networks would wait for minutes.
	stalled = time.Minute
	// patience is how long the same piece is tried. Time asleep doesn't count.
	patience = 10 * time.Minute
	// firstPause is the time before trying again, doubled up to lastPause.
	firstPause, lastPause = time.Second, 15 * time.Second
)

// StartUpload announces an archive, which fails if the server has no room for
// it.
func (c *Client) StartUpload(ctx context.Context, project string, a Archive) (domain.Upload, error) {
	var out domain.Upload
	return out, c.do(ctx, "POST", uploadsPath(project), "", domain.CreateUploadRequest{Files: a.Files, Size: a.Size}, &out)
}

// GetUpload returns an upload that can still be continued or deployed.
func (c *Client) GetUpload(ctx context.Context, project, id string) (domain.Upload, error) {
	var out domain.Upload
	return out, c.do(ctx, "GET", uploadsPath(project)+"/"+esc(id), "", nil, &out)
}

func uploadsPath(project string) string { return "/v1/projects/" + esc(project) + "/uploads" }

// SendUpload sends what the server doesn't have yet of an archive that was
// announced with StartUpload. A lost connection costs at most one piece.
func (c *Client) SendUpload(ctx context.Context, project string, u domain.Upload, pieceSize int64, a Archive, on UploadEvents) error {
	if report := on.Sent; report != nil {
		// A connection that was given up can still read for a moment.
		var mu sync.Mutex
		on.Sent = func(n int64) {
			mu.Lock()
			defer mu.Unlock()
			report(n)
		}
	}
	sending, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &pieces{ctx: sending, size: int(pieceSize), skip: u.Received, full: make(chan piece), free: make(chan []byte, 2)}
	p.free <- nil // Two buffers: one is filled while the other is sent.
	p.free <- nil
	sent := make(chan error, 1)
	go func() {
		defer cancel() // Ends packing if sending failed.
		for next := range p.full {
			attempts, err := c.sendPiece(sending, project, u.ID, next, on)
			if err != nil {
				sent <- err
				return
			}
			if attempts > 1 { // For the same reason, its data may still be read.
				next.data = nil
			}
			p.free <- next.data[:0]
		}
		sent <- nil
	}()
	err := a.Pack(p, func(n int64) { p.packed = n })
	if err == nil {
		err = p.flush()
	}
	close(p.full)
	if e := <-sent; e != nil {
		err = e // The reason why packing was cancelled.
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// piece is a part of an archive.
type piece struct {
	offset int64
	data   []byte
	// The bytes of files packed before and after it.
	before, after int64
}

// pieces cuts what is written to it into pieces.
type pieces struct {
	ctx    context.Context
	size   int
	skip   int64 // Bytes the server has already.
	full   chan piece
	free   chan []byte
	packed int64

	next piece
	open bool // next has a buffer.
}

func (p *pieces) Write(b []byte) (int, error) {
	n := len(b)
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	if skip := min(p.skip-p.next.offset, int64(len(b))); skip > 0 {
		b = b[skip:]
		p.next.offset += skip
		p.next.before = p.packed
	}
	for len(b) > 0 {
		if !p.open {
			select {
			case p.next.data = <-p.free:
				p.open = true
			case <-p.ctx.Done():
				return 0, p.ctx.Err()
			}
		}
		part := min(len(b), p.size-len(p.next.data))
		p.next.data = append(p.next.data, b[:part]...)
		b = b[part:]
		if len(p.next.data) == p.size {
			if err := p.flush(); err != nil {
				return 0, err
			}
		}
	}
	return n, nil
}

// flush hands the current piece over to be sent.
func (p *pieces) flush() error {
	if !p.open {
		return nil
	}
	p.next.after = p.packed
	select {
	case p.full <- p.next:
	case <-p.ctx.Done():
		return p.ctx.Err()
	}
	p.next = piece{offset: p.next.offset + int64(len(p.next.data)), before: p.packed}
	p.open = false
	return nil
}

func (c *Client) sendPiece(ctx context.Context, project, id string, p piece, on UploadEvents) (attempts int, err error) {
	path := uploadsPath(project) + "/" + esc(id) + "?offset=" + strconv.FormatInt(p.offset, 10)
	err = c.persist(ctx, patience, on.Lost, func(ctx context.Context, moved func()) (bool, error) {
		attempts++
		b := &body{contentType: "application/octet-stream", size: int64(len(p.data)), open: func() io.Reader {
			return &counted{r: bytes.NewReader(p.data), report: func(n int64) {
				moved()
				if on.Sent != nil {
					on.Sent(p.before + int64(float64(p.after-p.before)*float64(n)/float64(len(p.data))))
				}
			}}
		}}
		return c.once(ctx, c.patient(), "PUT", path, "", b, nil)
	})
	return attempts, err
}

// CompleteUpload has the server check and unpack an archive that was sent
// completely, which takes a while for a large one.
func (c *Client) CompleteUpload(ctx context.Context, project, id string) (domain.Upload, error) {
	var out domain.Upload
	// The server goes on when a connection ends, for example because a proxy
	// didn't want to wait. Asking again waits for the same result.
	return out, c.persist(ctx, 3*patience, nil, func(ctx context.Context, _ func()) (bool, error) {
		return c.once(ctx, c.patient(), "POST", uploadsPath(project)+"/"+esc(id)+"/complete", "", nil, &out)
	})
}

// patient is the HTTP client without its limit for a whole request.
func (c *Client) patient() *http.Client {
	h := *c.http
	h.Timeout = 0
	return &h
}

// persist repeats a request for as long as patience lasts, if it failed for a
// reason that may pass. The request calls moved whenever it makes progress.
func (c *Client) persist(ctx context.Context, patience time.Duration, lost func(error), request func(ctx context.Context, moved func()) (transient bool, err error)) error {
	start := time.Now()
	for pause := firstPause; ; pause = min(2*pause, lastPause) {
		attempt, cancel := context.WithCancel(ctx)
		watch := time.AfterFunc(stalled, cancel)
		transient, err := request(attempt, func() { watch.Reset(stalled) })
		watch.Stop()
		hung := attempt.Err() != nil
		cancel()
		if err == nil || ctx.Err() != nil {
			return err
		}
		if hung {
			transient, err = true, domain.Errorf(domain.CodeUnavailable, "the connection to %s stopped responding", c.base)
		}
		if !transient || time.Since(start) > patience {
			return err
		}
		if lost != nil {
			lost(err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

// counted reports how much of a body was read.
type counted struct {
	r      io.Reader
	n      int64
	report func(int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if c.n += int64(n); n > 0 {
		c.report(c.n)
	}
	return n, err
}
