package api

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"csmoments.org/backend/internal/db"
	"csmoments.org/backend/internal/models"
	"csmoments.org/backend/internal/quota"
)

// multipartOverheadBytes is slack added on top of MaxDemoSizeBytes when
// capping the raw request body, to account for the multipart boundary and
// field headers surrounding the actual file bytes.
const multipartOverheadBytes = 64 * 1024

type demoPlayerResponse struct {
	SteamID64    int64    `json:"steam_id64"`
	PlayerName   string   `json:"player_name"`
	TeamIndex    int      `json:"team_index"`
	Kills        int      `json:"kills"`
	Deaths       int      `json:"deaths"`
	Assists      int      `json:"assists"`
	ADR          float64  `json:"adr"`
	RatingApprox *float64 `json:"rating_approx,omitempty"`
	EntryKills   int      `json:"entry_kills"`
	IsUploader   bool     `json:"is_uploader"`
}

type demoRoundResponse struct {
	RoundNumber     int    `json:"round_number"`
	WinnerTeamIndex *int   `json:"winner_team_index,omitempty"`
	WinReason       string `json:"win_reason"`
}

type demoResponse struct {
	ID               string    `json:"id"`
	Status           string    `json:"status"`
	OriginalFilename string    `json:"original_filename"`
	RawSizeBytes     int64     `json:"raw_size_bytes"`
	MapName          *string   `json:"map_name,omitempty"`
	ErrorMessage     *string   `json:"error_message,omitempty"`
	UploadedAt       time.Time `json:"uploaded_at"`

	DurationSeconds *int    `json:"duration_seconds,omitempty"`
	Team0Name       *string `json:"team0_name,omitempty"`
	Team0Score      *int    `json:"team0_score,omitempty"`
	Team1Name       *string `json:"team1_name,omitempty"`
	Team1Score      *int    `json:"team1_score,omitempty"`

	Players []demoPlayerResponse `json:"players,omitempty"`
	Rounds  []demoRoundResponse  `json:"rounds,omitempty"`
}

func toDemoResponse(d *models.Demo) demoResponse {
	resp := demoResponse{
		ID:               d.ID,
		Status:           string(d.Status),
		OriginalFilename: d.OriginalFilename,
		RawSizeBytes:     d.RawSizeBytes,
		MapName:          d.MapName,
		ErrorMessage:     d.ErrorMessage,
		UploadedAt:       d.UploadedAt,
	}
	if d.Status == models.DemoStatusReady {
		resp.DurationSeconds = d.DurationSeconds
		resp.Team0Name = &d.Team0Name
		resp.Team0Score = d.Team0Score
		resp.Team1Name = &d.Team1Name
		resp.Team1Score = d.Team1Score
	}
	return resp
}

func (s *Server) handleUploadDemo(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxDemoSizeBytes+multipartOverheadBytes)

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "expected multipart/form-data")
		return
	}

	part, err := nextFilePart(mr, "file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing_file", "expected a \"file\" field with the demo")
		return
	}
	defer part.Close()

	if err := os.MkdirAll(s.cfg.TempDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to prepare upload directory")
		return
	}

	tmpFile, err := os.CreateTemp(s.cfg.TempDir, "upload-*.dem")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create temp file")
		return
	}
	tmpPath := tmpFile.Name()
	cleanupTemp := true
	defer func() {
		tmpFile.Close()
		if cleanupTemp {
			os.Remove(tmpPath)
		}
	}()

	rawSize, err := io.Copy(tmpFile, part)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "demo exceeds the maximum allowed size")
			return
		}
		writeError(w, http.StatusBadRequest, "upload_failed", "failed to read uploaded file")
		return
	}
	if err := tmpFile.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to finalize temp file")
		return
	}

	if rawSize > s.cfg.MaxDemoSizeBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "demo exceeds the maximum allowed size")
		return
	}

	demo, err := s.reserveAndCreateDemo(r.Context(), user.ID, sanitizeFilename(part.FileName()), rawSize)
	if err != nil {
		if errors.Is(err, quota.ErrQuotaExceeded) {
			writeError(w, http.StatusForbidden, "quota_exceeded", "storage is full; new uploads are temporarily disabled")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to record upload")
		return
	}

	finalPath := s.tempDemoPath(demo.ID)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to store uploaded file")
		return
	}
	cleanupTemp = false

	writeJSON(w, http.StatusCreated, toDemoResponse(demo))
}

// reserveAndCreateDemo runs the quota check and the demos-row insert in a
// single transaction, so a rejected reservation never leaves a dangling row
// and a committed row is never missing its quota reservation.
func (s *Server) reserveAndCreateDemo(ctx context.Context, uploaderID, originalFilename string, rawSize int64) (*models.Demo, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := quota.Reserve(ctx, tx, rawSize, s.cfg.MaxDemoCount, s.cfg.MaxTotalStorageBytes); err != nil {
		return nil, err
	}

	demo, err := db.CreateDemoTx(ctx, tx, uploaderID, originalFilename, rawSize)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return demo, nil
}

// tempDemoPath is the deterministic on-disk location for a demo between
// upload and the worker picking it up — named by demo id so the worker can
// find it without a dedicated temp-path column in the demos table.
func (s *Server) tempDemoPath(demoID string) string {
	return filepath.Join(s.cfg.TempDir, demoID+".dem")
}

const maxFilenameLength = 200

// sanitizeFilename takes the client-supplied upload filename and makes it
// safe to store and, later, to reflect into a Content-Disposition header
// when presigning a download — it's never used to build an actual filesystem
// path (demos are stored/looked up by UUID), but an unfiltered filename
// containing a quote or control character could otherwise inject extra
// directives into that header. filepath.Base also drops any directory
// components a client might send.
func sanitizeFilename(name string) string {
	name = filepath.Base(name)

	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '-' || r == '_' || r == ' ' || r == '(' || r == ')':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}

	clean := strings.TrimSpace(b.String())
	if len(clean) > maxFilenameLength {
		clean = clean[:maxFilenameLength]
	}
	if clean == "" || clean == "." || clean == ".." {
		return "upload.dem"
	}
	return clean
}

func nextFilePart(mr *multipart.Reader, fieldName string) (*multipart.Part, error) {
	for {
		part, err := mr.NextPart()
		if err != nil {
			return nil, err
		}
		if part.FormName() == fieldName && part.FileName() != "" {
			return part, nil
		}
		part.Close()
	}
}

func (s *Server) handleListDemos(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())

	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	demos, err := db.ListDemosByUploader(r.Context(), s.pool, user.ID, r.URL.Query().Get("status"), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to list demos")
		return
	}

	out := make([]demoResponse, 0, len(demos))
	for _, d := range demos {
		out = append(out, toDemoResponse(d))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetDemo(w http.ResponseWriter, r *http.Request) {
	demo, ok := s.loadOwnedDemo(w, r)
	if !ok {
		return
	}

	resp := toDemoResponse(demo)
	if demo.Status == models.DemoStatusReady {
		players, err := db.GetDemoPlayers(r.Context(), s.pool, demo.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to load scoreboard")
			return
		}
		rounds, err := db.GetDemoRounds(r.Context(), s.pool, demo.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to load rounds")
			return
		}
		resp.Players = toPlayerResponses(players)
		resp.Rounds = toRoundResponses(rounds)
	}

	writeJSON(w, http.StatusOK, resp)
}

func toPlayerResponses(players []models.DemoPlayer) []demoPlayerResponse {
	out := make([]demoPlayerResponse, 0, len(players))
	for _, p := range players {
		out = append(out, demoPlayerResponse{
			SteamID64:    p.SteamID64,
			PlayerName:   p.PlayerName,
			TeamIndex:    p.TeamIndex,
			Kills:        p.Kills,
			Deaths:       p.Deaths,
			Assists:      p.Assists,
			ADR:          p.ADR,
			RatingApprox: p.RatingApprox,
			EntryKills:   p.EntryKills,
			IsUploader:   p.IsUploader,
		})
	}
	return out
}

func toRoundResponses(rounds []models.DemoRound) []demoRoundResponse {
	out := make([]demoRoundResponse, 0, len(rounds))
	for _, r := range rounds {
		out = append(out, demoRoundResponse{
			RoundNumber:     r.RoundNumber,
			WinnerTeamIndex: r.WinnerTeamIndex,
			WinReason:       r.WinReason,
		})
	}
	return out
}
