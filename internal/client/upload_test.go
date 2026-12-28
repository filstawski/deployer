package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/filstawski/deployer/internal/domain"
)

// receiver is a server that keeps what is uploaded to it. fail can break a
// request; it is called with the number of the request.
type receiver struct {
	*httptest.Server
	mu       sync.Mutex
	got      []byte
	requests int
	fail     func(n int, w http.ResponseWriter, r *http.Request) bool
}

func newReceiver(t *testing.T, fail func(n int, w http.ResponseWriter, r *http.Request) bool) (*receiver, *Client) {
	t.Helper()
	s := &receiver{fail: fail}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests++
		n := s.requests
		s.mu.Unlock()
		if s.fail != nil && s.fail(n, w, r) {
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method == "PUT" {
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			if offset == len(s.got) {
				s.got = append(s.got, body...)
			} else if offset+len(body) > len(s.got) {
				w.WriteHeader(http.StatusConflict)
				json.NewEncoder(w).Encode(domain.Envelope[any]{Error: domain.Errorf(domain.CodeInvalidState, "a gap at %d", offset)})
				return
			}
		}
		json.NewEncoder(w).Encode(domain.Envelope[any]{Data: domain.Upload{ID: "upl_1", Digest: "abc", Received: int64(len(s.got))}})
	}))
	t.Cleanup(s.Close)
	c, err := New(s.URL, "token", Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s, c
}

// impatient shortens the waits of uploads for a test.
func impatient(t *testing.T) {
	before := []time.Duration{stalled, patience, firstPause}
	stalled, patience, firstPause = 200*time.Millisecond, 2*time.Second, time.Millisecond
	t.Cleanup(func() { stalled, patience, firstPause = before[0], before[1], before[2] })
}

// parts is an archive that is written in parts of odd sizes.
func parts(data []byte) Archive {
	return Archive{Files: 1, Size: int64(len(data)), Pack: func(w io.Writer, packed func(int64)) error {
		for n := 0; n < len(data); {
			part := data[n:min(n+777, len(data))]
			n += len(part)
			packed(int64(n))
			if _, err := w.Write(part); err != nil {
				return err
			}
		}
		return nil
	}}
}

func randomBytes(n int) []byte {
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(rand.IntN(256))
	}
	return data
}

func TestSendUpload(t *testing.T) {
	data := randomBytes(10_000)
	for _, size := range []int64{1000, 777, 9_999, 10_000, 20_000} {
		for _, received := range []int64{0, 1, 777, 5_000, 9_999, 10_000} {
			s, c := newReceiver(t, nil)
			s.got = slices.Clone(data[:received])
			var sent []int64
			err := c.SendUpload(t.Context(), "shop", domain.Upload{ID: "upl_1", Received: received}, size, parts(data), UploadEvents{Sent: func(n int64) { sent = append(sent, n) }})
			if err != nil || !bytes.Equal(s.got, data) {
				t.Fatalf("pieces of %d after %d: %d bytes arrived: %v", size, received, len(s.got), err)
			}
			if want := int((10_000 - received + size - 1) / size); s.requests != want {
				t.Errorf("pieces of %d after %d: %d requests, want %d", size, received, s.requests, want)
			}
			if received < 10_000 && (!slices.IsSorted(sent) || sent[len(sent)-1] != 10_000 || sent[0] < received) {
				t.Errorf("pieces of %d after %d: reported %v", size, received, sent)
			}
		}
	}
}

func TestSendUploadSurvivesBadConnections(t *testing.T) {
	impatient(t)
	data := randomBytes(50_000)
	drop := func(w http.ResponseWriter) {
		conn, _, _ := http.NewResponseController(w).Hijack()
		conn.Close()
	}
	var hung sync.WaitGroup
	s, c := newReceiver(t, func(n int, w http.ResponseWriter, r *http.Request) bool {
		switch n {
		case 2: // Before anything arrived.
			drop(w)
		case 4: // In the middle of a piece.
			io.CopyN(io.Discard, r.Body, 5_000)
			drop(w)
		case 6: // A proxy whose server restarts.
			http.Error(w, "<h1>Bad Gateway</h1>", http.StatusBadGateway)
		case 7:
			http.Error(w, "slow down", http.StatusTooManyRequests)
		case 9: // Nothing more is heard of it.
			hung.Add(1)
			defer hung.Done()
			io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
				t.Error("the client did not give up a connection that hangs")
			}
		default:
			return false
		}
		return true
	})
	lost := 0
	err := c.SendUpload(t.Context(), "shop", domain.Upload{ID: "upl_1"}, 10_000, parts(data), UploadEvents{Lost: func(error) { lost++ }})
	hung.Wait()
	if err != nil || !bytes.Equal(s.got, data) || lost != 5 {
		t.Fatalf("%d bytes arrived, lost the connection %d times: %v", len(s.got), lost, err)
	}
}

func TestSendUploadGivesUp(t *testing.T) {
	impatient(t)
	patience = 50 * time.Millisecond
	data := randomBytes(50_000)
	refuse := func(code domain.Code, status int) func(int, http.ResponseWriter, *http.Request) bool {
		return func(n int, w http.ResponseWriter, _ *http.Request) bool {
			if n < 2 {
				return false
			}
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(domain.Envelope[any]{Error: domain.Errorf(code, "refused")})
			return true
		}
	}
	// The server's own answers are final, except that it is unavailable.
	s, c := newReceiver(t, refuse(domain.CodeQuotaExceeded, http.StatusTooManyRequests))
	if err := c.SendUpload(t.Context(), "shop", domain.Upload{ID: "upl_1"}, 10_000, parts(data), UploadEvents{}); domain.CodeOf(err) != domain.CodeQuotaExceeded || s.requests != 2 {
		t.Fatalf("refused: %v after %d requests", err, s.requests)
	}
	s, c = newReceiver(t, refuse(domain.CodeUnavailable, http.StatusServiceUnavailable))
	if err := c.SendUpload(t.Context(), "shop", domain.Upload{ID: "upl_1"}, 10_000, parts(data), UploadEvents{}); domain.CodeOf(err) != domain.CodeUnavailable || s.requests < 3 {
		t.Fatalf("unavailable: %v after %d requests", err, s.requests)
	}

	// Errors of the archive and of the person are passed on.
	_, c = newReceiver(t, nil)
	broken := Archive{Pack: func(w io.Writer, _ func(int64)) error {
		w.Write(data)
		return fmt.Errorf("a file changed")
	}}
	if err := c.SendUpload(t.Context(), "shop", domain.Upload{ID: "upl_1"}, 10_000, broken, UploadEvents{}); err == nil || err.Error() != "a file changed" {
		t.Fatalf("broken archive: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, c = newReceiver(t, func(n int, _ http.ResponseWriter, _ *http.Request) bool {
		if n == 2 {
			cancel()
		}
		return false
	})
	if err := c.SendUpload(ctx, "shop", domain.Upload{ID: "upl_1"}, 10_000, parts(data), UploadEvents{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

// Unpacking can take longer than a proxy waits.
func TestCompleteUploadAsksAgain(t *testing.T) {
	impatient(t)
	s, c := newReceiver(t, func(n int, w http.ResponseWriter, r *http.Request) bool {
		switch n {
		case 1:
			w.WriteHeader(524) // Cloudflare: the server took too long.
		case 2:
			<-r.Context().Done()
		default:
			return false
		}
		return true
	})
	if u, err := c.CompleteUpload(t.Context(), "shop", "upl_1"); err != nil || !u.Complete() || s.requests != 3 {
		t.Fatalf("%+v %v after %d requests", u, err, s.requests)
	}
}
