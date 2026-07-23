package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"csmoments.org/backend/internal/db"
	"csmoments.org/backend/internal/models"
	"csmoments.org/backend/internal/quota"
)

const presignExpiry = 15 * time.Minute

type presignResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
	Filename  string    `json:"filename"`
}

func (s *Server) handleDownloadDemo(w http.ResponseWriter, r *http.Request) {
	demo, ok := s.loadOwnedDemo(w, r)
	if !ok {
		return
	}
	if demo.Status != models.DemoStatusReady || demo.StorageKeyDemo == nil {
		writeError(w, http.StatusConflict, "not_ready", "demo is not ready for download yet")
		return
	}

	var expectedSize int64
	if demo.CompressedSizeBytes != nil {
		expectedSize = *demo.CompressedSizeBytes
	}
	if !s.verifyStoredObject(w, r, *demo.StorageKeyDemo, expectedSize) {
		return
	}

	filename := strings.TrimSuffix(demo.OriginalFilename, ".dem") + ".dem.zst"
	url, err := s.store.PresignGet(r.Context(), *demo.StorageKeyDemo, presignExpiry, filename)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create download link")
		return
	}

	writeJSON(w, http.StatusOK, presignResponse{URL: url, ExpiresAt: time.Now().Add(presignExpiry), Filename: filename})
}

func (s *Server) handleDownloadLog(w http.ResponseWriter, r *http.Request) {
	demo, ok := s.loadOwnedDemo(w, r)
	if !ok {
		return
	}
	if demo.Status != models.DemoStatusReady || demo.StorageKeyLog == nil {
		writeError(w, http.StatusConflict, "not_ready", "demo log is not ready yet")
		return
	}

	var expectedSize int64
	if demo.LogSizeBytes != nil {
		expectedSize = *demo.LogSizeBytes
	}
	if !s.verifyStoredObject(w, r, *demo.StorageKeyLog, expectedSize) {
		return
	}

	filename := strings.TrimSuffix(demo.OriginalFilename, ".dem") + "-log.txt"
	url, err := s.store.PresignGet(r.Context(), *demo.StorageKeyLog, presignExpiry, filename)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create log link")
		return
	}

	writeJSON(w, http.StatusOK, presignResponse{URL: url, ExpiresAt: time.Now().Add(presignExpiry), Filename: filename})
}

// loadOwnedDemo fetches a demo by path id and confirms it belongs to the
// caller, writing a 404 (not distinguishing "missing" from "not yours") and
// returning ok=false if either check fails.
func (s *Server) loadOwnedDemo(w http.ResponseWriter, r *http.Request) (*models.Demo, bool) {
	user := userFromContext(r.Context())
	demo, err := db.GetDemo(r.Context(), s.pool, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "demo not found")
			return nil, false
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load demo")
		return nil, false
	}
	if demo.UploaderID != user.ID {
		writeError(w, http.StatusNotFound, "not_found", "demo not found")
		return nil, false
	}
	return demo, true
}

// verifyStoredObject HEADs key before handing out a presigned GET for it —
// catching a missing object or a size that's drifted from what's recorded
// in Postgres with a clear 500, instead of a link that 404s or silently
// serves the wrong bytes.
func (s *Server) verifyStoredObject(w http.ResponseWriter, r *http.Request, key string, expectedSize int64) bool {
	info, err := s.store.Head(r.Context(), key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to verify stored file")
		return false
	}
	if info == nil {
		writeError(w, http.StatusInternalServerError, "storage_missing", "stored file is missing — this demo's data may be corrupted")
		return false
	}
	if expectedSize > 0 && info.Size != expectedSize {
		writeError(w, http.StatusInternalServerError, "storage_size_mismatch", "stored file size does not match records — this demo's data may be corrupted")
		return false
	}
	return true
}

// handleDeleteDemo removes a demo's storage objects (best-effort — a
// dangling orphaned object is preferable to blocking deletion on a flaky
// storage backend), its row, and its quota reservation, all serialized
// against the worker's own claim via a row lock so a demo can't be deleted
// out from under an in-flight processing run.
func (s *Server) handleDeleteDemo(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	id := r.PathValue("id")

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	var uploaderID string
	var status models.DemoStatus
	var rawSize int64
	var compressedSize, logSize *int64
	var storageKeyDemo, storageKeyLog *string

	err = tx.QueryRow(r.Context(), `
		SELECT uploader_id, status, raw_size_bytes, compressed_size_bytes, log_size_bytes, storage_key_demo, storage_key_log
		FROM demos WHERE id = $1 FOR UPDATE
	`, id).Scan(&uploaderID, &status, &rawSize, &compressedSize, &logSize, &storageKeyDemo, &storageKeyLog)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "not_found", "demo not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load demo")
		return
	}
	if uploaderID != user.ID {
		writeError(w, http.StatusNotFound, "not_found", "demo not found")
		return
	}

	if storageKeyDemo != nil {
		if err := s.store.Delete(r.Context(), *storageKeyDemo); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to delete stored demo")
			return
		}
	}
	if storageKeyLog != nil {
		if err := s.store.Delete(r.Context(), *storageKeyLog); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to delete stored log")
			return
		}
	}

	// A 'failed' demo already had its reservation released by the worker at
	// failure time — releasing it again here would double-count and corrupt
	// storage_counters.
	if status != models.DemoStatusFailed {
		releaseBytes := rawSize
		if status == models.DemoStatusReady {
			releaseBytes = 0
			if compressedSize != nil {
				releaseBytes += *compressedSize
			}
			if logSize != nil {
				releaseBytes += *logSize
			}
		}
		if err := quota.Release(r.Context(), tx, releaseBytes); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to release quota")
			return
		}
	}

	if err := db.DeleteDemoRow(r.Context(), tx, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to delete demo")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to commit deletion")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
