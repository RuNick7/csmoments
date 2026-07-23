package api

import "net/http"

type statusResponse struct {
	DemoCount        int64 `json:"demo_count"`
	DemoCountMax     int64 `json:"demo_count_max"`
	TotalBytes       int64 `json:"total_bytes"`
	TotalBytesMax    int64 `json:"total_bytes_max"`
	AcceptingUploads bool  `json:"accepting_uploads"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var demoCount, totalBytes int64
	err := s.pool.QueryRow(r.Context(), `SELECT demo_count, total_bytes FROM storage_counters WHERE id = 1`).
		Scan(&demoCount, &totalBytes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load storage status")
		return
	}

	writeJSON(w, http.StatusOK, statusResponse{
		DemoCount:        demoCount,
		DemoCountMax:     s.cfg.MaxDemoCount,
		TotalBytes:       totalBytes,
		TotalBytesMax:    s.cfg.MaxTotalStorageBytes,
		AcceptingUploads: demoCount < s.cfg.MaxDemoCount && totalBytes < s.cfg.MaxTotalStorageBytes,
	})
}
