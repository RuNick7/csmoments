// Package models holds the core domain structs shared across internal packages.
package models

import "time"

type User struct {
	ID           string
	Email        string
	PasswordHash string
	DisplayName  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Session struct {
	TokenHash  []byte
	UserID     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
	UserAgent  string
	IPAddress  string
}

type DemoStatus string

const (
	DemoStatusUploaded   DemoStatus = "uploaded"
	DemoStatusProcessing DemoStatus = "processing"
	DemoStatusReady      DemoStatus = "ready"
	DemoStatusFailed     DemoStatus = "failed"
)

type Demo struct {
	ID                  string
	UploaderID          string
	OriginalFilename    string
	Status              DemoStatus
	RawSizeBytes        int64
	CompressedSizeBytes *int64
	LogSizeBytes        *int64
	MapName             *string
	DemoRecordedAt      *time.Time
	StorageKeyDemo      *string
	StorageKeyLog       *string
	ErrorMessage        *string
	UploadedAt          time.Time
	ProcessingStartedAt *time.Time
	ProcessedAt         *time.Time

	DurationSeconds *int
	Team0Name       string
	Team0Score      *int
	Team1Name       string
	Team1Score      *int
}

// DemoPlayer is one row of a demo's per-match scoreboard (M4.5).
type DemoPlayer struct {
	SteamID64    int64
	PlayerName   string
	TeamIndex    int
	Kills        int
	Deaths       int
	Assists      int
	DamageTotal  int
	ADR          float64
	RatingApprox *float64
	EntryKills   int
	IsUploader   bool
}

// DemoRound is one row of a demo's round-by-round timeline (M4.5).
type DemoRound struct {
	RoundNumber     int
	WinnerTeamIndex *int
	WinReason       string
}

type StorageCounters struct {
	DemoCount  int64
	TotalBytes int64
}
