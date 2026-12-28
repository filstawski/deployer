package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/filstawski/deployer/internal/domain"
)

const uploadColumns = "id, project_id, digest, files, size, received, created_at, active_at"

// waiting selects the uploads that can still be continued or deployed. Its
// parameter is the time domain.UploadLifetime ago.
const waiting = "operation_id = '' AND active_at > ?"

func (t *Tx) uploadsSince() int64 { return ms(t.now.Add(-domain.UploadLifetime)) }

// InsertUpload stores an announced upload.
func (t *Tx) InsertUpload(u domain.Upload, actor string) error {
	_, err := t.q.ExecContext(t.ctx, "INSERT INTO uploads ("+uploadColumns+", created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		u.ID, u.ProjectID, u.Digest, u.Files, u.Size, u.Received, ms(u.CreatedAt), ms(t.now), actor)
	return err
}

// WaitingUploads returns the number of uploads that can still be continued or
// deployed, and the bytes that those still being sent will need on disk beyond
// what has arrived.
func (t *Tx) WaitingUploads() (n int, missing int64, err error) {
	err = t.q.QueryRowContext(t.ctx, "SELECT COUNT(*), COALESCE(SUM(CASE WHEN digest = '' THEN MAX(size - received, 0) ELSE 0 END), 0) FROM uploads WHERE "+waiting,
		t.uploadsSince()).Scan(&n, &missing)
	return n, missing, err
}

// WaitingUpload returns a project's upload that can still be continued or
// deployed.
func (t *Tx) WaitingUpload(id, projectID string) (domain.Upload, error) {
	u, err := scanUpload(t.q.QueryRowContext(t.ctx, "SELECT "+uploadColumns+" FROM uploads WHERE id = ? AND project_id = ? AND "+waiting,
		id, projectID, t.uploadsSince()))
	if errors.Is(err, sql.ErrNoRows) {
		return u, uploadGone(id)
	}
	return u, err
}

// SaveUpload records what has arrived of an upload, which keeps it for another
// domain.UploadLifetime.
func (t *Tx) SaveUpload(u domain.Upload) (domain.Upload, error) {
	_, err := t.q.ExecContext(t.ctx, "UPDATE uploads SET digest = ?, files = ?, size = ?, received = ?, active_at = ? WHERE id = ?",
		u.Digest, u.Files, u.Size, u.Received, ms(t.now), u.ID)
	u.ExpiresAt = t.now.Add(domain.UploadLifetime)
	return u, err
}

// DeleteUpload forgets an upload that can't be used.
func (t *Tx) DeleteUpload(id string) error {
	_, err := t.q.ExecContext(t.ctx, "DELETE FROM uploads WHERE id = ?", id)
	return err
}

// UploadDigest returns the digest of a project's upload, also after it was
// deployed. Requests with the same content count as the same request, since a
// client that tries again uploads again.
func (t *Tx) UploadDigest(id, projectID string) (string, error) {
	var digest string
	err := t.q.QueryRowContext(t.ctx, "SELECT digest FROM uploads WHERE id = ? AND project_id = ?", id, projectID).Scan(&digest)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", uploadGone(id)
	case err == nil && digest == "":
		return "", domain.Errorf(domain.CodeInvalidState, "upload %q is not complete", id).
			WithHint("send the rest of it, then POST to its /complete")
	}
	return digest, err
}

// ClaimUpload gives a project's upload to the operation that deploys it. Each
// upload can be claimed once.
func (t *Tx) ClaimUpload(id, projectID, operationID string) error {
	res, err := t.q.ExecContext(t.ctx, "UPDATE uploads SET operation_id = ? WHERE id = ? AND project_id = ? AND digest != '' AND "+waiting,
		operationID, id, projectID, t.uploadsSince())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); n == 1 || err != nil {
		return err
	}
	return uploadGone(id)
}

func uploadGone(id string) error {
	return domain.Errorf(domain.CodeNotFound, "upload %q not found", id).
		WithHint("an upload can be deployed once, and is removed after %s without activity; upload the folder again", domain.FormatDuration(domain.UploadLifetime))
}

func scanUpload(row *sql.Row) (u domain.Upload, err error) {
	var created, active int64
	err = row.Scan(&u.ID, &u.ProjectID, &u.Digest, &u.Files, &u.Size, &u.Received, &created, &active)
	u.CreatedAt, u.ExpiresAt = fromMS(created), fromMS(active).Add(domain.UploadLifetime)
	return u, err
}

// OperationUpload returns the upload an operation deploys. ok is false if it
// deploys none.
func (s *Store) OperationUpload(ctx context.Context, operationID string) (u domain.Upload, ok bool, err error) {
	u, err = scanUpload(s.db.QueryRowContext(ctx, "SELECT "+uploadColumns+" FROM uploads WHERE operation_id = ? AND operation_id != ''", operationID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Upload{}, false, nil
	}
	return u, err == nil, err
}

// NeededUploads returns the IDs of the uploads whose files are still needed:
// those waiting to be continued or deployed, and those an operation is
// deploying.
func (s *Store) NeededUploads(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM uploads WHERE "+waiting+`
		UNION ALL SELECT u.id FROM uploads u JOIN operations o ON o.id = u.operation_id WHERE o.status IN ('queued', 'running')`,
		ms(s.now().Add(-domain.UploadLifetime)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	needed := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		needed[id] = true
	}
	return needed, rows.Err()
}
