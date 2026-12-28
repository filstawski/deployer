package domain

import "time"

// SourceUpload is the Source of a deployment that was built from an uploaded
// folder instead of a commit.
const SourceUpload = "upload"

// UploadRef stands where a deployment built from Git has its branch. Clients
// that don't know Source show it as one.
const UploadRef = "upload"

// Limits of one upload. How large its files may be is up to the server; see
// UploadLimits.
const (
	MaxUploadFiles = 50_000
	// UploadPieceSize is the largest piece of an archive a request can carry.
	// It is small enough for the proxies in front of most servers, and little
	// is lost when a connection drops.
	UploadPieceSize = 32 << 20
)

// UploadLifetime is how long an upload is kept after its last piece arrived,
// to be continued or deployed.
const UploadLifetime = 24 * time.Hour

// Upload is a folder sent to the server in pieces:
//
//	POST /v1/projects/{project}/uploads                    announces it
//	PUT  /v1/projects/{project}/uploads/{upload}?offset=N  sends a piece
//	POST /v1/projects/{project}/uploads/{upload}/complete  checks and unpacks it
//
// It is then deployed by naming its ID in a create or update request, which
// uses it up.
type Upload struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	// Digest is the SHA-256 of the folder's content: names, bytes, and which
	// files are executable. It becomes the deployment's commit. It is empty
	// until the upload is complete.
	Digest string `json:"digest,omitempty"`
	Files  int    `json:"files"`
	// Size is the size of the files in bytes. Until the upload is complete,
	// Files and Size are what was announced.
	Size int64 `json:"size"`
	// Received is how much of the archive has arrived, in bytes. The next
	// piece starts there.
	Received  int64     `json:"received"`
	CreatedAt time.Time `json:"created_at"`
	// ExpiresAt moves with every piece.
	ExpiresAt time.Time `json:"expires_at"`
}

// Complete reports whether the upload can be deployed.
func (u Upload) Complete() bool { return u.Digest != "" }

// CreateUploadRequest announces an upload, so that a server without room for
// it can say so before anything is sent.
type CreateUploadRequest struct {
	Files int   `json:"files"`
	Size  int64 `json:"size"` // Bytes of all files.
}

// UploadLimits tells clients what a server accepts. Servers that can't
// receive folders don't report it.
type UploadLimits struct {
	MaxSize   int64 `json:"max_size"` // Bytes of all files.
	MaxFiles  int   `json:"max_files"`
	PieceSize int64 `json:"piece_size"`
}
