package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/filstawski/deployer/internal/bundle"
	"github.com/filstawski/deployer/internal/client"
	"github.com/filstawski/deployer/internal/domain"
	"github.com/filstawski/deployer/internal/fakes"
	"github.com/filstawski/deployer/internal/testenv"
)

func archive(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := bundle.Pack(&b, []bundle.File{
		{Path: "deployer.yaml", Data: []byte(fakes.StaticRecipe)},
		{Path: "public/index.html", Data: []byte("hello")},
	}, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestUploads(t *testing.T) {
	env := testenv.New(t)
	ctx := context.Background()
	admin, err := client.New(env.Server.URL, env.AdminToken, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	status, err := admin.Status(ctx)
	if err != nil || status.Uploads == nil || *status.Uploads != (domain.UploadLimits{MaxSize: 10 << 30, MaxFiles: 50_000, PieceSize: 32 << 20}) {
		t.Fatalf("status: %+v %v", status.Uploads, err)
	}
	mine, err := admin.CreateProject(ctx, domain.CreateProjectRequest{Name: "my-site"}, "")
	if err != nil || mine.Repository != "" {
		t.Fatalf("project without a repository: %+v %v", mine, err)
	}
	other, _ := admin.CreateProject(ctx, domain.CreateProjectRequest{Name: "other"}, "")

	data := archive(t)
	folder := client.Archive{Files: 2, Size: 100, Pack: func(w io.Writer, packed func(int64)) error {
		packed(100)
		_, err := w.Write(data)
		return err
	}}
	var sent int64
	c, _ := client.New(env.Server.URL, env.Token(t, "ci", domain.Roles["deployer"], mine.ID), client.Options{})
	started, err := c.StartUpload(ctx, "my-site", folder)
	if err != nil || started.ProjectID != mine.ID || started.Complete() {
		t.Fatalf("started: %+v %v", started, err)
	}
	if err := c.SendUpload(ctx, "my-site", started, 50, folder, client.UploadEvents{Sent: func(n int64) { sent = n }}); err != nil || sent != 100 {
		t.Fatalf("sent %d: %v", sent, err)
	}
	if u, err := c.GetUpload(ctx, "my-site", started.ID); err != nil || u.Received != int64(len(data)) {
		t.Fatalf("received: %+v %v", u, err)
	}
	u, err := c.CompleteUpload(ctx, "my-site", started.ID)
	if err != nil || !u.Complete() || u.Files != 2 {
		t.Fatalf("completed: %+v %v", u, err)
	}
	resp, err := c.Deploy(ctx, domain.CreateDeploymentRequest{Project: "my-site", Upload: u.ID, Name: "hello"}, "")
	if err != nil || !resp.Deployment.Uploaded() || resp.Deployment.URL != "https://hello.previews.test" {
		t.Fatalf("deploy: %+v %v", resp.Deployment, err)
	}
	if op, err := c.Wait(ctx, resp.Operation.ID, nil); err != nil || op.Status != domain.OpSucceeded {
		t.Fatalf("operation: %+v %v", op, err)
	}

	// A token can only upload to projects it may deploy.
	if _, err := c.StartUpload(ctx, other.Name, folder); domain.CodeOf(err) != domain.CodeNotFound {
		t.Fatalf("upload to another project: %v", err)
	}
	if _, err := admin.GetUpload(ctx, other.Name, started.ID); domain.CodeOf(err) != domain.CodeNotFound {
		t.Fatalf("upload of another project: %v", err)
	}
	viewer, _ := client.New(env.Server.URL, env.Token(t, "viewer", domain.Roles["viewer"], mine.ID), client.Options{})
	if _, err := viewer.StartUpload(ctx, "my-site", folder); domain.CodeOf(err) != domain.CodeForbidden {
		t.Fatalf("viewer uploaded: %v", err)
	}
	// A piece is refused by its announced size, before anything is read.
	for query, want := range map[string]string{"?offset=0": "up to 32 MB", "": "?offset=", "?offset=-1": "?offset="} {
		req := httptest.NewRequest("PUT", "/v1/projects/my-site/uploads/"+started.ID+query, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+env.AdminToken)
		req.ContentLength = domain.UploadPieceSize + 1
		rec := httptest.NewRecorder()
		env.Server.Config.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%q: %d %s", query, rec.Code, rec.Body)
		}
	}
}

// The server's deadlines are meant for small requests, and a piece may take
// longer to arrive.
func TestSlowUpload(t *testing.T) {
	env := testenv.New(t)
	call(t, env, env.AdminToken, "POST", "/v1/projects", domain.CreateProjectRequest{Name: "my-site"})
	c, _ := client.New(env.Server.URL, env.AdminToken, client.Options{})
	u, err := c.StartUpload(t.Context(), "my-site", client.Archive{Files: 2, Size: 100})
	if err != nil {
		t.Fatal(err)
	}
	slow := httptest.NewUnstartedServer(env.Server.Config.Handler)
	slow.Config.ReadTimeout, slow.Config.WriteTimeout = 150*time.Millisecond, 150*time.Millisecond
	slow.Start()
	defer slow.Close()

	data := archive(t)
	r, w := io.Pipe()
	go func() {
		w.Write(data[:len(data)/2])
		time.Sleep(400 * time.Millisecond)
		w.Write(data[len(data)/2:])
		w.Close()
	}()
	req, _ := http.NewRequest("PUT", slow.URL+"/v1/projects/my-site/uploads/"+u.ID+"?offset=0", r)
	req.Header.Set("Authorization", "Bearer "+env.AdminToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}
