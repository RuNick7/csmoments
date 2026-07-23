// Package processing implements the background pipeline that turns an
// uploaded .dem file into a compressed archive, a parsed text event log, and
// (from M4.5 onward) structured per-match stats — then uploads both
// artifacts and flips the demo to 'ready' or 'failed'.
package processing

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"csmoments.org/backend/internal/config"
	"csmoments.org/backend/internal/db"
	"csmoments.org/backend/internal/models"
	"csmoments.org/backend/internal/quota"
	"csmoments.org/backend/internal/storage"
)

const pollInterval = 2 * time.Second

type Worker struct {
	pool  *pgxpool.Pool
	store storage.Storage
	cfg   *config.Config
}

func NewWorker(pool *pgxpool.Pool, store storage.Storage, cfg *config.Config) *Worker {
	return &Worker{pool: pool, store: store, cfg: cfg}
}

// Run polls for uploaded demos and processes them one at a time until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for w.processOne(ctx) {
				// keep draining the queue without waiting for the next tick
			}
		}
	}
}

// processOne claims a single 'uploaded' demo (if any) and processes it.
// Returns true if a demo was claimed, so the caller can immediately try for
// another instead of waiting for the next poll tick.
func (w *Worker) processOne(ctx context.Context) bool {
	id, rawSize, ok, err := w.claimNext(ctx)
	if err != nil {
		log.Printf("processing: claim failed: %v", err)
		return false
	}
	if !ok {
		return false
	}

	if err := w.process(ctx, id, rawSize); err != nil {
		log.Printf("processing: demo %s failed: %v", id, err)
		w.markFailed(ctx, id, rawSize, err)
	}
	return true
}

// claimNext atomically moves one 'uploaded' demo to 'processing' using
// SELECT ... FOR UPDATE SKIP LOCKED, so multiple worker goroutines/processes
// can share the queue without a separate broker.
func (w *Worker) claimNext(ctx context.Context) (id string, rawSize int64, ok bool, err error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return "", 0, false, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		SELECT id, raw_size_bytes FROM demos
		WHERE status = 'uploaded'
		ORDER BY uploaded_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&id, &rawSize)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, false, nil
		}
		return "", 0, false, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE demos SET status = 'processing', processing_started_at = now() WHERE id = $1
	`, id); err != nil {
		return "", 0, false, err
	}

	return id, rawSize, true, tx.Commit(ctx)
}

func (w *Worker) process(ctx context.Context, demoID string, rawSize int64) error {
	rawPath := filepath.Join(w.cfg.TempDir, demoID+".dem")
	defer os.Remove(rawPath)

	compressedSize, demoKey, err := w.compressAndUpload(ctx, demoID, rawPath)
	if err != nil {
		return err
	}

	parseResult, logSize, logKey, err := w.parseAndUploadLog(ctx, demoID, rawPath)
	if err != nil {
		// The compressed demo already made it to storage before parsing
		// failed — clean up that partial upload so it doesn't orphan an
		// object nothing will ever reference again.
		if delErr := w.store.Delete(ctx, demoKey); delErr != nil {
			log.Printf("processing: cleanup of partial upload %s: %v", demoKey, delErr)
		}
		return err
	}

	return w.markReady(ctx, demoID, rawSize, compressedSize, demoKey, logSize, logKey, parseResult)
}

// compressAndUpload reads the raw demo, zstd-compresses it, and uploads the
// result to storage, returning the compressed size and its storage key.
func (w *Worker) compressAndUpload(ctx context.Context, demoID, rawPath string) (int64, string, error) {
	rawFile, err := os.Open(rawPath)
	if err != nil {
		return 0, "", err
	}
	defer rawFile.Close()

	compressedPath := filepath.Join(w.cfg.TempDir, demoID+".dem.zst.tmp")
	compressedFile, err := os.Create(compressedPath)
	if err != nil {
		return 0, "", err
	}
	defer func() {
		compressedFile.Close()
		os.Remove(compressedPath)
	}()

	compressedSize, err := CompressToWriter(compressedFile, rawFile)
	if err != nil {
		return 0, "", err
	}
	if _, err := compressedFile.Seek(0, 0); err != nil {
		return 0, "", err
	}

	demoKey := "demos/" + demoID + "/replay.dem.zst"
	if err := w.store.Put(ctx, demoKey, compressedFile, compressedSize, "application/zstd"); err != nil {
		return 0, "", err
	}
	return compressedSize, demoKey, nil
}

// parseAndUploadLog re-reads the raw (uncompressed) demo — separately from
// compressAndUpload, per the plan — parses it into a plain-text event log,
// uploads that log, and returns the structured M4.5 stats from the same pass.
func (w *Worker) parseAndUploadLog(ctx context.Context, demoID, rawPath string) (*ParseResult, int64, string, error) {
	rawFile, err := os.Open(rawPath)
	if err != nil {
		return nil, 0, "", err
	}
	defer rawFile.Close()

	logPath := filepath.Join(w.cfg.TempDir, demoID+".log.tmp")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, 0, "", err
	}
	defer func() {
		logFile.Close()
		os.Remove(logPath)
	}()

	result, err := ParseDemo(rawFile, logFile)
	if err != nil {
		return nil, 0, "", err
	}

	logInfo, err := logFile.Stat()
	if err != nil {
		return nil, 0, "", err
	}
	logSize := logInfo.Size()
	if _, err := logFile.Seek(0, 0); err != nil {
		return nil, 0, "", err
	}

	logKey := "demos/" + demoID + "/log.txt"
	if err := w.store.Put(ctx, logKey, logFile, logSize, "text/plain; charset=utf-8"); err != nil {
		return nil, 0, "", err
	}
	return result, logSize, logKey, nil
}

func (w *Worker) markReady(ctx context.Context, demoID string, rawSize, compressedSize int64, demoKey string, logSize int64, logKey string, parsed *ParseResult) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	storedSize := compressedSize + logSize
	if err := quota.AdjustBytes(ctx, tx, storedSize-rawSize); err != nil {
		return err
	}

	players, rounds := toDBStats(parsed)
	summary := db.MatchSummary{
		MapName:         parsed.MapName,
		DurationSeconds: parsed.DurationSeconds,
		Team0Name:       parsed.Team0Name,
		Team0Score:      parsed.Team0Score,
		Team1Name:       parsed.Team1Name,
		Team1Score:      parsed.Team1Score,
	}
	if err := db.SaveMatchStatsTx(ctx, tx, demoID, summary, players, rounds); err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE demos
		SET status = 'ready', compressed_size_bytes = $2, log_size_bytes = $3,
		    storage_key_demo = $4, storage_key_log = $5, processed_at = now()
		WHERE id = $1
	`, demoID, compressedSize, logSize, demoKey, logKey)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// toDBStats converts the parser's in-memory stats into DB rows. Bots (which
// always report SteamID64 == 0) get a synthetic negative id so multiple bots
// in one demo don't collide on the (demo_id, steam_id64) primary key.
func toDBStats(parsed *ParseResult) ([]models.DemoPlayer, []models.DemoRound) {
	totalRounds := len(parsed.Rounds)

	players := make([]models.DemoPlayer, 0, len(parsed.Players))
	botSeq := int64(-1)
	for _, p := range parsed.Players {
		steamID := int64(p.SteamID64)
		if steamID == 0 {
			steamID = botSeq
			botSeq--
		}
		rating := p.RatingApprox(totalRounds)
		players = append(players, models.DemoPlayer{
			SteamID64:    steamID,
			PlayerName:   p.Name,
			TeamIndex:    p.TeamIndex,
			Kills:        p.Kills,
			Deaths:       p.Deaths,
			Assists:      p.Assists,
			DamageTotal:  p.DamageTotal,
			ADR:          p.ADR(totalRounds),
			RatingApprox: &rating,
			EntryKills:   p.EntryKills,
		})
	}

	rounds := make([]models.DemoRound, 0, totalRounds)
	for _, r := range parsed.Rounds {
		var winner *int
		if r.WinnerTeamIndex >= 0 {
			idx := r.WinnerTeamIndex
			winner = &idx
		}
		rounds = append(rounds, models.DemoRound{RoundNumber: r.RoundNumber, WinnerTeamIndex: winner, WinReason: r.WinReason})
	}

	return players, rounds
}

func (w *Worker) markFailed(ctx context.Context, demoID string, rawSize int64, cause error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		log.Printf("processing: marking %s failed: %v", demoID, err)
		return
	}
	defer tx.Rollback(ctx)

	if err := quota.Release(ctx, tx, rawSize); err != nil {
		log.Printf("processing: releasing quota for %s: %v", demoID, err)
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE demos SET status = 'failed', error_message = $2, processed_at = now() WHERE id = $1
	`, demoID, cause.Error()); err != nil {
		log.Printf("processing: recording failure for %s: %v", demoID, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("processing: committing failure for %s: %v", demoID, err)
	}
}

// RecoverStuck runs once at startup: any demo left in 'processing' from a
// crash/redeploy is retried if its temp file survived, or marked failed
// (asking the uploader to resubmit) if the file is gone.
func RecoverStuck(ctx context.Context, pool *pgxpool.Pool, tempDir string) error {
	rows, err := pool.Query(ctx, `SELECT id, raw_size_bytes FROM demos WHERE status = 'processing'`)
	if err != nil {
		return err
	}
	type stuckDemo struct {
		id      string
		rawSize int64
	}
	var stuck []stuckDemo
	for rows.Next() {
		var d stuckDemo
		if err := rows.Scan(&d.id, &d.rawSize); err != nil {
			rows.Close()
			return err
		}
		stuck = append(stuck, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, d := range stuck {
		rawPath := filepath.Join(tempDir, d.id+".dem")
		if _, err := os.Stat(rawPath); err == nil {
			_, err := pool.Exec(ctx, `UPDATE demos SET status = 'uploaded' WHERE id = $1`, d.id)
			if err != nil {
				return err
			}
			log.Printf("recovered stuck demo %s back to uploaded", d.id)
			continue
		}

		// The temp file is gone, so this demo can never be finished — mark it
		// failed and release its quota reservation (from upload time) in the
		// same transaction, same as the normal markFailed() path takes.
		if err := failStuckDemo(ctx, pool, d.id, d.rawSize); err != nil {
			return err
		}
		log.Printf("marked stuck demo %s failed (temp file missing)", d.id)
	}
	return nil
}

func failStuckDemo(ctx context.Context, pool *pgxpool.Pool, demoID string, rawSize int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := quota.Release(ctx, tx, rawSize); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE demos SET status = 'failed', error_message = 'lost after server restart, please re-upload'
		WHERE id = $1
	`, demoID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
