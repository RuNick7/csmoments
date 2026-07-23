package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"csmoments.org/backend/internal/models"
)

const demoColumns = `
	id, uploader_id, original_filename, status, raw_size_bytes, compressed_size_bytes,
	log_size_bytes, map_name, demo_recorded_at, storage_key_demo, storage_key_log,
	error_message, uploaded_at, processing_started_at, processed_at,
	duration_seconds, team0_name, team0_score, team1_name, team1_score
`

func scanDemo(row pgx.Row) (*models.Demo, error) {
	var d models.Demo
	err := row.Scan(
		&d.ID, &d.UploaderID, &d.OriginalFilename, &d.Status, &d.RawSizeBytes, &d.CompressedSizeBytes,
		&d.LogSizeBytes, &d.MapName, &d.DemoRecordedAt, &d.StorageKeyDemo, &d.StorageKeyLog,
		&d.ErrorMessage, &d.UploadedAt, &d.ProcessingStartedAt, &d.ProcessedAt,
		&d.DurationSeconds, &d.Team0Name, &d.Team0Score, &d.Team1Name, &d.Team1Score,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

// CreateDemoTx inserts a new demo row with status 'uploaded'. It must run
// inside the same transaction as quota.Reserve, so the row and the quota
// reservation commit or roll back together.
func CreateDemoTx(ctx context.Context, tx pgx.Tx, uploaderID, originalFilename string, rawSizeBytes int64) (*models.Demo, error) {
	row := tx.QueryRow(ctx, `
		INSERT INTO demos (uploader_id, original_filename, status, raw_size_bytes)
		VALUES ($1, $2, 'uploaded', $3)
		RETURNING `+demoColumns, uploaderID, originalFilename, rawSizeBytes)
	return scanDemo(row)
}

// GetDemo looks up a demo by id. Returns ErrNotFound if absent.
func GetDemo(ctx context.Context, pool *pgxpool.Pool, id string) (*models.Demo, error) {
	row := pool.QueryRow(ctx, `SELECT `+demoColumns+` FROM demos WHERE id = $1`, id)
	return scanDemo(row)
}

// ListDemosByUploader returns uploaderID's demos, most recent first, optionally filtered by status.
func ListDemosByUploader(ctx context.Context, pool *pgxpool.Pool, uploaderID string, status string, limit, offset int) ([]*models.Demo, error) {
	var rows pgx.Rows
	var err error
	if status != "" {
		rows, err = pool.Query(ctx, `
			SELECT `+demoColumns+` FROM demos
			WHERE uploader_id = $1 AND status = $2
			ORDER BY uploaded_at DESC LIMIT $3 OFFSET $4
		`, uploaderID, status, limit, offset)
	} else {
		rows, err = pool.Query(ctx, `
			SELECT `+demoColumns+` FROM demos
			WHERE uploader_id = $1
			ORDER BY uploaded_at DESC LIMIT $2 OFFSET $3
		`, uploaderID, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var demos []*models.Demo
	for rows.Next() {
		d, err := scanDemo(rows)
		if err != nil {
			return nil, err
		}
		demos = append(demos, d)
	}
	return demos, rows.Err()
}

// DeleteDemoRow removes a demo row (the caller is responsible for deleting
// the corresponding storage objects and releasing the quota reservation).
func DeleteDemoRow(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `DELETE FROM demos WHERE id = $1`, id)
	return err
}
