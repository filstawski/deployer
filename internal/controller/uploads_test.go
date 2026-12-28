package controller

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/filstawski/deployer/internal/bundle"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/fakes"
)

// upload sends a folder with a static site that shows text.
func (h *harness) upload(project domain.Project, text string) domain.Upload {
	h.t.Helper()
	u, err := h.send(project, site(h.t, text), 1<<20)
	if err != nil {
		h.t.Fatal(err)
	}
	return u
}

// announced is more than the sites in these tests hold.
var announced = domain.CreateUploadRequest{Files: 2, Size: 1000}

// send uploads an archive in pieces.
func (h *harness) send(project domain.Project, archive *bytes.Buffer, pieceSize int) (domain.Upload, error) {
	ctx := context.Background()
	u, err := h.ctrl.CreateUpload(ctx, "tok_1", project, announced)
	if err != nil {
		return u, err
	}
	for archive.Len() > 0 {
		if u, err = h.ctrl.AddToUpload(ctx, project, u.ID, u.Received, bytes.NewReader(archive.Next(pieceSize))); err != nil {
			return u, err
		}
	}
	return h.ctrl.CompleteUpload(ctx, "tok_1", project, u.ID)
}

func site(t *testing.T, text string) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	if err := bundle.Pack(&b, []bundle.File{
		{Path: "deployer.yaml", Data: []byte(fakes.StaticRecipe)},
		{Path: "public/index.html", Data: []byte(text)},
	}, nil); err != nil {
		t.Fatal(err)
	}
	return &b
}

// stored lists the uploads on disk.
func (h *harness) stored() []string {
	entries, _ := os.ReadDir(h.ctrl.uploadsDir())
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func TestDeployUpload(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	local, err := h.store.CreateProject(ctx, "tok_1", domain.CreateProjectRequest{Name: "my-site"}, "")
	if err != nil {
		t.Fatal(err)
	}
	u := h.upload(local, "one")
	if len(u.Digest) != 64 || u.Files != 2 || !u.ExpiresAt.Equal(h.clock().Add(domain.UploadLifetime)) {
		t.Fatalf("upload: %+v", u)
	}
	resp, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: u.ID}, "key")
	if err != nil {
		t.Fatal(err)
	}
	if op := h.wait(resp.Operation.ID); op.Status != domain.OpSucceeded {
		t.Fatalf("create: %+v", op.Error)
	}
	d := h.get(resp.Deployment.ID)
	if d.State != domain.StateRunning || !d.Uploaded() || d.Ref != domain.UploadRef || d.Commit != u.Digest || !strings.HasPrefix(d.Name, "my-site-") || len(d.Name) != len("my-site-k7m2q") {
		t.Fatalf("deployment: %+v", d)
	}
	if spec := h.runtime.Built(d.ID); filepath.Base(spec.Static) != "public" {
		t.Fatalf("built: %+v", spec)
	}

	// The files go once their operation has ended, and repeating the request
	// still answers with the original result.
	h.ctrl.Reconcile(ctx)
	if files := h.stored(); len(files) != 0 {
		t.Fatalf("kept %v", files)
	}
	for _, id := range []string{u.ID, h.upload(local, "one").ID} { // A client may also upload again.
		again, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: id}, "key")
		if err != nil || again.Deployment.ID != d.ID {
			t.Fatalf("repeated: %+v %v", again.Deployment, err)
		}
	}
	if _, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: h.upload(local, "two").ID}, "key"); domain.CodeOf(err) != domain.CodeIdempotencyConflict {
		t.Fatalf("other content with the same key: %v", err)
	}
	if _, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: u.ID}, ""); domain.CodeOf(err) != domain.CodeNotFound {
		t.Fatalf("deployed twice: %v", err)
	}

	// The same content changes nothing; other content becomes the new version.
	r := updateResult(t, h.update(d.Name, domain.UpdateDeploymentRequest{Upload: h.upload(local, "one").ID}))
	if r.Changed {
		t.Fatalf("unchanged upload rebuilt: %+v", r)
	}
	if logs, _ := h.ctrl.Logs(ctx, d, LogsRequest{Source: LogsBuild}); !strings.Contains(logs.Logs, "has not changed") {
		t.Fatalf("log: %q", logs.Logs)
	}
	next := h.upload(local, "two")
	r = updateResult(t, h.update(d.Name, domain.UpdateDeploymentRequest{Upload: next.ID}))
	if got := h.get(d.ID); !r.Changed || r.Commit != next.Digest || got.Commit != next.Digest || got.URL != d.URL {
		t.Fatalf("updated: %+v %+v", r, got)
	}
}

func TestUploadRules(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	local, _ := h.store.CreateProject(ctx, "tok_1", domain.CreateProjectRequest{Name: "my-site"}, "")
	wants := func(what string, err error, code domain.Code, text string) {
		t.Helper()
		if e, ok := domain.AsError(err); !ok || e.Code != code || !strings.Contains(e.Message+" "+e.Hint, text) {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Ref: "main"}, "")
	wants("ref without a repository", err, domain.CodeInvalidInput, "deployer deploy my-site ./FOLDER")
	_, err = h.ctrl.Branches(ctx, local)
	wants("branches without a repository", err, domain.CodeInvalidInput, "no Git repository")
	_, err = h.ctrl.VerifyProject(ctx, "tok_1", local, "")
	wants("verify without a repository", err, domain.CodeInvalidInput, "no Git repository")

	u := h.upload(local, "one")
	_, err = h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Ref: "main", Upload: u.ID}, "")
	wants("ref and upload", err, domain.CodeInvalidInput, "not both")
	_, err = h.ctrl.Deploy(ctx, "tok_1", h.project, domain.CreateDeploymentRequest{Upload: u.ID}, "")
	wants("another project's upload", err, domain.CodeNotFound, "not found")

	// A failed request doesn't use the upload up.
	resp, err := h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: u.ID, Name: "site"}, "")
	if err != nil {
		t.Fatal(err)
	}
	h.wait(resp.Operation.ID)
	_, err = h.ctrl.Update(ctx, "tok_1", "site", "", domain.UpdateDeploymentRequest{})
	wants("update without a folder", err, domain.CodeInvalidState, "deployer update site ./FOLDER")
	_, err = h.ctrl.Update(ctx, "tok_1", "site", "", domain.UpdateDeploymentRequest{Ref: "main"})
	wants("update to a ref without a repository", err, domain.CodeInvalidInput, "no Git repository")

	broken, err := h.send(local, bytes.NewBufferString("not an archive"), 100)
	wants("broken archive", err, domain.CodeInvalidInput, ".tar.gz")
	_, err = h.ctrl.GetUpload(ctx, local, broken.ID)
	wants("broken archive afterwards", err, domain.CodeNotFound, "not found")
	if files := h.stored(); len(files) != 1 { // Only the deployed one, until the next pass.
		t.Errorf("stored: %v", files)
	}

	for what, req := range map[string]domain.CreateUploadRequest{
		"announce": {}, "administrator can raise": {Files: 1, Size: 11 << 30}, "the limit is 50000": {Files: 50_001},
	} {
		_, err = h.ctrl.CreateUpload(ctx, "tok_1", local, req)
		wants("announced "+what, err, domain.CodeInvalidInput, what)
	}
	u, err = h.ctrl.CreateUpload(ctx, "tok_1", local, announced)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ctrl.Deploy(ctx, "tok_1", local, domain.CreateDeploymentRequest{Upload: u.ID}, "")
	wants("deployed too early", err, domain.CodeInvalidState, "not complete")
	_, err = h.ctrl.CompleteUpload(ctx, "tok_1", local, u.ID)
	wants("completed empty", err, domain.CodeInvalidInput, "nothing has been uploaded")
}

// A preview can move between a branch and a folder with local changes.
func TestUpdateBetweenGitAndUpload(t *testing.T) {
	h := newHarness(t)
	before := h.running("design-a")
	u := h.upload(h.project, "local changes")
	r := updateResult(t, h.update("design-a", domain.UpdateDeploymentRequest{Upload: u.ID}))
	d := h.get("design-a")
	if !r.Changed || !d.Uploaded() || d.Ref != domain.UploadRef || d.Commit != u.Digest || d.Port == before.Port {
		t.Fatalf("to the upload: %+v %+v", r, d)
	}
	updateResult(t, h.update("design-a", domain.UpdateDeploymentRequest{Ref: "design/a"}))
	if d = h.get("design-a"); d.Uploaded() || d.Ref != "design/a" || d.Commit != before.Commit {
		t.Fatalf("back to the branch: %+v", d)
	}
}

func TestUploadHousekeeping(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	used, unused := h.upload(h.project, "used"), h.upload(h.project, "unused")

	// The files stay while their operation needs them, and as long as an upload
	// is added to.
	h.runtime.Set(func(r *fakes.Runtime) { r.Gate = make(chan struct{}) })
	resp := h.deploy(domain.CreateDeploymentRequest{Upload: used.ID})
	slow, err := h.ctrl.CreateUpload(ctx, "tok_1", h.project, announced)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(h.ctrl.uploadDir("upl_unknown"), 0o700); err != nil {
		t.Fatal(err)
	}
	h.advance(domain.UploadLifetime / 2)
	if slow, err = h.ctrl.AddToUpload(ctx, h.project, slow.ID, 0, strings.NewReader("x")); err != nil || !slow.ExpiresAt.Equal(h.clock().Add(domain.UploadLifetime)) {
		t.Fatalf("added: %+v %v", slow, err)
	}
	h.advance(domain.UploadLifetime / 2)
	h.ctrl.Reconcile(ctx)
	want := []string{used.ID, slow.ID}
	slices.Sort(want)
	if files := h.stored(); !slices.Equal(files, want) {
		t.Fatalf("kept %v, want %v", files, want)
	}
	if _, err := h.ctrl.Deploy(ctx, "tok_1", h.project, domain.CreateDeploymentRequest{Upload: unused.ID}, ""); domain.CodeOf(err) != domain.CodeNotFound {
		t.Fatalf("deployed after it expired: %v", err)
	}
	h.runtime.Set(func(r *fakes.Runtime) { close(r.Gate) })
	if op := h.wait(resp.Operation.ID); op.Status != domain.OpSucceeded {
		t.Fatalf("create: %+v", op.Error)
	}

	for range maxWaitingUploads - 1 { // One is still being sent.
		h.upload(h.project, "waiting")
	}
	if _, err := h.ctrl.CreateUpload(ctx, "tok_1", h.project, announced); domain.CodeOf(err) != domain.CodeQuotaExceeded {
		t.Fatalf("over the limit: %v", err)
	}
	h.advance(domain.UploadLifetime)
	h.ctrl.Reconcile(ctx)
	h.upload(h.project, "after")
}

// An interrupted build uses the same files again.
func TestUploadBuildResumes(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	u := h.upload(h.project, "one")
	resp := h.deploy(domain.CreateDeploymentRequest{Upload: u.ID})
	h.wait(resp.Operation.ID)
	d, err := h.store.UpdateDeployment(ctx, resp.Deployment.ID, func(d *domain.Deployment) error {
		d.State, d.Image, d.Commit = domain.StateBuilding, "", u.Digest
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.ctrl.handleCreate(ctx, resp.Operation); err != nil {
		t.Fatal(err)
	}
	if d := h.get(d.ID); d.State != domain.StateRunning || d.Commit != u.Digest || d.Image == "" {
		t.Fatalf("resumed: %+v", d)
	}
}

func TestUploadInPieces(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	whole := h.upload(h.project, "one")
	archive := site(t, "one").Bytes()
	if len(archive) < 100 {
		t.Fatalf("the archive has only %d bytes", len(archive))
	}
	u, err := h.ctrl.CreateUpload(ctx, "tok_1", h.project, announced)
	if err != nil || u.Complete() || u.Received != 0 {
		t.Fatalf("created: %+v %v", u, err)
	}
	add := func(from, to int) (domain.Upload, error) {
		return h.ctrl.AddToUpload(ctx, h.project, u.ID, int64(from), bytes.NewReader(archive[from:to]))
	}
	if u, err = add(0, 40); err != nil || u.Received != 40 {
		t.Fatalf("first piece: %+v %v", u, err)
	}
	// A client that lost the answer sends the piece again, even at once.
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if again, err := add(0, 40); err != nil || again.Received != 40 {
				t.Errorf("again: %+v %v", again, err)
			}
		})
	}
	wg.Wait()
	if _, err := add(60, 80); domain.CodeOf(err) != domain.CodeInvalidState || !strings.Contains(err.Error(), "starts at 40") {
		t.Fatalf("a gap: %v", err)
	}
	// A connection that ends early leaves nothing behind.
	if _, err := h.ctrl.AddToUpload(ctx, h.project, u.ID, 40, io.MultiReader(bytes.NewReader(archive[40:50]), brokenReader{})); domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("interrupted: %v", err)
	}
	if got, err := h.ctrl.GetUpload(ctx, h.project, u.ID); err != nil || got.Received != 40 {
		t.Fatalf("after the interruption: %+v %v", got, err)
	}
	if _, err = add(40, 90); err != nil {
		t.Fatal(err)
	}
	if u, err = add(90, len(archive)); err != nil || u.Received != int64(len(archive)) {
		t.Fatalf("last piece: %+v %v", u, err)
	}
	for range 2 { // Also when it is asked for again.
		done, err := h.ctrl.CompleteUpload(ctx, "tok_1", h.project, u.ID)
		if err != nil || done.Digest != whole.Digest || done.Files != 2 || done.Size != whole.Size || done.Size >= announced.Size {
			t.Fatalf("completed: %+v %v", done, err)
		}
	}
	entries, err := os.ReadDir(h.ctrl.uploadDir(u.ID))
	if err != nil || len(entries) != 1 || entries[0].Name() != contentFolder {
		t.Fatalf("the archive is still there: %v %v", entries, err)
	}
	if _, err := h.ctrl.AddToUpload(ctx, h.project, u.ID, 0, bytes.NewReader(make([]byte, domain.UploadPieceSize+1))); domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("piece over the limit: %v", err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestUploadHoldsWhatWasAnnounced(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	small := domain.CreateUploadRequest{Files: 1, Size: 1}
	u, err := h.ctrl.CreateUpload(ctx, "tok_1", h.project, small)
	if err != nil {
		t.Fatal(err)
	}
	archive := site(t, "more than one byte")
	if _, err := h.ctrl.AddToUpload(ctx, h.project, u.ID, 0, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ctrl.CompleteUpload(ctx, "tok_1", h.project, u.ID); domain.CodeOf(err) != domain.CodeInvalidInput || !strings.Contains(err.Error(), "announced") {
		t.Fatalf("more files: %v", err)
	}
	if files := h.stored(); len(files) != 0 {
		t.Fatalf("kept %v", files)
	}
	u, _ = h.ctrl.CreateUpload(ctx, "tok_1", h.project, small)
	large := bytes.NewReader(make([]byte, bundle.MaxPacked(small.Files, small.Size)+1))
	if _, err := h.ctrl.AddToUpload(ctx, h.project, u.ID, 0, large); domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("larger archive: %v", err)
	}
}

func TestUploadNeedsRoom(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	const gb = 1 << 30
	free := int64(8*gb + keepFree)
	h.ctrl.freeSpace = func(string) (int64, error) { return free, nil }
	create := func(size int64) (domain.Upload, error) {
		return h.ctrl.CreateUpload(ctx, "tok_1", h.project, domain.CreateUploadRequest{Files: 1, Size: size})
	}
	if _, err := create(5 * gb); err != nil {
		t.Fatal(err)
	}
	// The first one has not arrived yet, but its room is taken.
	_, err := create(4 * gb)
	if e, ok := domain.AsError(err); !ok || e.Code != domain.CodeQuotaExceeded || e.Message != "the server's disk has room for 3 GB, and the files are 4 GB" {
		t.Fatalf("no room: %v", err)
	}
	if _, err := create(3 * gb); err != nil {
		t.Fatalf("exactly the room: %v", err)
	}
	h.advance(domain.UploadLifetime)
	if _, err := create(8 * gb); err != nil {
		t.Fatalf("after the others expired: %v", err)
	}
	free = keepFree - 1
	if _, err := create(0); err != nil {
		t.Fatalf("nothing needs no room: %v", err)
	}
	if err := diskError(&os.PathError{Op: "write", Err: syscall.ENOSPC}); domain.CodeOf(err) != domain.CodeQuotaExceeded {
		t.Fatalf("full disk: %v", err)
	}
}

// The pieces are deleted while they are unpacked, so an upload can't be
// unpacked a second time after the server was interrupted.
func TestInterruptedUnpackingIsNoticed(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	u, _ := h.ctrl.CreateUpload(ctx, "tok_1", h.project, announced)
	if _, err := h.ctrl.AddToUpload(ctx, h.project, u.ID, 0, site(t, "one")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(h.ctrl.uploadDir(u.ID), contentFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ctrl.CompleteUpload(ctx, "tok_1", h.project, u.ID); domain.CodeOf(err) != domain.CodeInvalidState || !strings.Contains(err.Error(), "restarted") {
		t.Fatalf("completed: %v", err)
	}
	if files := h.stored(); len(files) != 0 {
		t.Fatalf("kept %v", files)
	}
}
