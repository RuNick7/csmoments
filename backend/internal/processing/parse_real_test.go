package processing

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestParseDemo_RealFile runs against an actual CS2 demo dropped in
// testdata/ (gitignored — see testdata/README.md). It's skipped when no such
// file is present, so it doesn't break environments/CI without one, but
// exercises the exact M4 verification criteria from the project plan when a
// real demo is available: non-empty log with kill/round lines, monotonic
// timestamps, and plausible structured stats.
func TestParseDemo_RealFile(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "*.dem"))
	if err != nil || len(matches) == 0 {
		t.Skip("no .dem file in testdata/ — skipping real-file parse test")
	}
	demoPath := matches[0]

	f, err := os.Open(demoPath)
	if err != nil {
		t.Fatalf("opening %s: %v", demoPath, err)
	}
	defer f.Close()

	var logBuf strings.Builder
	result, err := ParseDemo(f, &logBuf)
	if err != nil {
		t.Fatalf("ParseDemo(%s): %v", demoPath, err)
	}

	logText := logBuf.String()
	if logText == "" {
		t.Fatal("expected a non-empty text log")
	}

	lines := strings.Split(strings.TrimRight(logText, "\n"), "\n")
	t.Logf("log: %d lines, first: %q, last: %q", len(lines), lines[0], lines[len(lines)-1])

	var sawKill, sawRoundStart, sawRoundEnd bool
	lastClockSeconds := -1
	for _, line := range lines {
		if strings.Contains(line, "killed") {
			sawKill = true
		}
		if strings.Contains(line, "Round") && strings.Contains(line, "start") {
			sawRoundStart = true
		}
		if strings.Contains(line, "Round") && strings.Contains(line, "end") {
			sawRoundEnd = true
		}

		if secs, ok := clockSecondsFromLine(line); ok {
			if secs < lastClockSeconds {
				t.Errorf("non-monotonic timestamp: line %q (%ds) came after %ds", line, secs, lastClockSeconds)
			}
			lastClockSeconds = secs
		}
	}

	if !sawKill {
		t.Error("expected at least one kill line in the log")
	}
	if !sawRoundStart {
		t.Error("expected at least one 'Round N start' line in the log")
	}
	if !sawRoundEnd {
		t.Error("expected at least one 'Round N end' line in the log")
	}

	t.Logf("map=%s duration=%ds team0=%s(%d) team1=%s(%d) players=%d rounds=%d",
		result.MapName, result.DurationSeconds, result.Team0Name, result.Team0Score,
		result.Team1Name, result.Team1Score, len(result.Players), len(result.Rounds))

	if result.MapName == "" {
		t.Error("expected a non-empty map name")
	}
	if len(result.Rounds) == 0 {
		t.Error("expected at least one parsed round")
	}
	if len(result.Players) == 0 {
		t.Error("expected at least one player in the scoreboard")
	}

	totalKills := 0
	for _, p := range result.Players {
		t.Logf("  player %-20s team=%d K=%d D=%d A=%d ADR=%.1f rating=%.2f entry=%d",
			p.Name, p.TeamIndex, p.Kills, p.Deaths, p.Assists, p.ADR(len(result.Rounds)), p.RatingApprox(len(result.Rounds)), p.EntryKills)
		totalKills += p.Kills
	}
	if totalKills == 0 {
		t.Error("expected at least one recorded kill across all players")
	}
}

// clockSecondsFromLine extracts the "[mm:ss]" prefix from a log line, if present.
func clockSecondsFromLine(line string) (int, bool) {
	if len(line) < 6 || line[0] != '[' {
		return 0, false
	}
	end := strings.IndexByte(line, ']')
	if end < 0 {
		return 0, false
	}
	clock := line[1:end]
	parts := strings.SplitN(clock, ":", 2)
	if len(parts) != 2 {
		return 0, false
	}
	m, err1 := strconv.Atoi(parts[0])
	s, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return m*60 + s, true
}
