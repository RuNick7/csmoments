// Package quota enforces the single shared storage limit (demo count and
// total bytes) described in the project plan: one global limit, no
// per-user quotas, reject new uploads once full.
package quota

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrQuotaExceeded = errors.New("storage quota exceeded")

// Reserve locks the singleton storage_counters row and, if adding sizeBytes
// would stay within maxDemoCount/maxTotalBytes, increments both counters.
// Must run inside the same transaction that inserts the demos row, so the
// reservation and the row are committed or rolled back together.
func Reserve(ctx context.Context, tx pgx.Tx, sizeBytes, maxDemoCount, maxTotalBytes int64) error {
	var demoCount, totalBytes int64
	err := tx.QueryRow(ctx, `
		SELECT demo_count, total_bytes FROM storage_counters WHERE id = 1 FOR UPDATE
	`).Scan(&demoCount, &totalBytes)
	if err != nil {
		return fmt.Errorf("locking storage_counters: %w", err)
	}

	if demoCount+1 > maxDemoCount || totalBytes+sizeBytes > maxTotalBytes {
		return ErrQuotaExceeded
	}

	_, err = tx.Exec(ctx, `
		UPDATE storage_counters
		SET demo_count = demo_count + 1, total_bytes = total_bytes + $1, updated_at = now()
		WHERE id = 1
	`, sizeBytes)
	if err != nil {
		return fmt.Errorf("updating storage_counters: %w", err)
	}
	return nil
}

// Release undoes a Reserve of sizeBytes (used when a reserved demo is deleted
// or its processing fails before any bytes were durably stored).
func Release(ctx context.Context, tx pgx.Tx, sizeBytes int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE storage_counters
		SET demo_count = demo_count - 1, total_bytes = total_bytes - $1, updated_at = now()
		WHERE id = 1
	`, sizeBytes)
	if err != nil {
		return fmt.Errorf("releasing storage_counters reservation: %w", err)
	}
	return nil
}

// AdjustBytes changes total_bytes by delta without touching demo_count — used
// after processing succeeds, to move the reservation from the raw upload size
// to the actual stored size (compressed demo + text log).
func AdjustBytes(ctx context.Context, tx pgx.Tx, delta int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE storage_counters SET total_bytes = total_bytes + $1, updated_at = now() WHERE id = 1
	`, delta)
	if err != nil {
		return fmt.Errorf("adjusting storage_counters bytes: %w", err)
	}
	return nil
}
