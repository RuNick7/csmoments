package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"csmoments.org/backend/internal/models"
)

// MatchSummary is the demos-table portion of the M4.5 parse result.
type MatchSummary struct {
	MapName         string
	DurationSeconds int
	Team0Name       string
	Team0Score      int
	Team1Name       string
	Team1Score      int
}

// SaveMatchStatsTx writes the demos-table match summary plus the full
// per-player and per-round breakdown, all in the caller's transaction so it
// commits atomically with the status='ready' update.
func SaveMatchStatsTx(ctx context.Context, tx pgx.Tx, demoID string, summary MatchSummary, players []models.DemoPlayer, rounds []models.DemoRound) error {
	_, err := tx.Exec(ctx, `
		UPDATE demos
		SET map_name = $2, duration_seconds = $3, team0_name = $4, team0_score = $5, team1_name = $6, team1_score = $7
		WHERE id = $1
	`, demoID, summary.MapName, summary.DurationSeconds, summary.Team0Name, summary.Team0Score, summary.Team1Name, summary.Team1Score)
	if err != nil {
		return err
	}

	for _, p := range players {
		_, err := tx.Exec(ctx, `
			INSERT INTO demo_players
				(demo_id, steam_id64, player_name, team_index, kills, deaths, assists, damage_total, adr, rating_approx, entry_kills, is_uploader)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`, demoID, p.SteamID64, p.PlayerName, p.TeamIndex, p.Kills, p.Deaths, p.Assists, p.DamageTotal, p.ADR, p.RatingApprox, p.EntryKills, p.IsUploader)
		if err != nil {
			return err
		}
	}

	for _, r := range rounds {
		_, err := tx.Exec(ctx, `
			INSERT INTO demo_rounds (demo_id, round_number, winner_team_index, win_reason)
			VALUES ($1, $2, $3, $4)
		`, demoID, r.RoundNumber, r.WinnerTeamIndex, r.WinReason)
		if err != nil {
			return err
		}
	}

	return nil
}

// GetDemoPlayers returns a demo's scoreboard, ordered team then kills descending.
func GetDemoPlayers(ctx context.Context, pool *pgxpool.Pool, demoID string) ([]models.DemoPlayer, error) {
	rows, err := pool.Query(ctx, `
		SELECT steam_id64, player_name, team_index, kills, deaths, assists, damage_total, adr, rating_approx, entry_kills, is_uploader
		FROM demo_players WHERE demo_id = $1 ORDER BY team_index, kills DESC
	`, demoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var players []models.DemoPlayer
	for rows.Next() {
		var p models.DemoPlayer
		if err := rows.Scan(&p.SteamID64, &p.PlayerName, &p.TeamIndex, &p.Kills, &p.Deaths, &p.Assists,
			&p.DamageTotal, &p.ADR, &p.RatingApprox, &p.EntryKills, &p.IsUploader); err != nil {
			return nil, err
		}
		players = append(players, p)
	}
	return players, rows.Err()
}

// GetDemoRounds returns a demo's round-by-round timeline, in order.
func GetDemoRounds(ctx context.Context, pool *pgxpool.Pool, demoID string) ([]models.DemoRound, error) {
	rows, err := pool.Query(ctx, `
		SELECT round_number, winner_team_index, win_reason
		FROM demo_rounds WHERE demo_id = $1 ORDER BY round_number
	`, demoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rounds []models.DemoRound
	for rows.Next() {
		var r models.DemoRound
		if err := rows.Scan(&r.RoundNumber, &r.WinnerTeamIndex, &r.WinReason); err != nil {
			return nil, err
		}
		rounds = append(rounds, r)
	}
	return rounds, rows.Err()
}
