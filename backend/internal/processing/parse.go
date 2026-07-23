package processing

import (
	"fmt"
	"io"
	"time"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
	demomsg "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"
)

// PlayerStat is one row of the per-match scoreboard (M4.5). TeamIndex groups
// players by their match-long roster (fixed at the first live round), not by
// their in-game CT/T side, which swaps at halftime.
type PlayerStat struct {
	SteamID64   uint64
	Name        string
	TeamIndex   int
	Kills       int
	Deaths      int
	Assists     int
	DamageTotal int
	EntryKills  int
}

// ADR is average damage per round across the whole match.
func (p *PlayerStat) ADR(totalRounds int) float64 {
	if totalRounds == 0 {
		return 0
	}
	return float64(p.DamageTotal) / float64(totalRounds)
}

// RatingApprox is a deliberately simple K/D/ADR-based fallback score, not
// HLTV's undisclosed Rating 2.0 formula — see the project plan's notes on
// why the full KAST/Impact formula is out of scope for this pass.
func (p *PlayerStat) RatingApprox(totalRounds int) float64 {
	if totalRounds == 0 {
		return 0
	}
	kpr := float64(p.Kills) / float64(totalRounds)
	dpr := float64(p.Deaths) / float64(totalRounds)
	apr := float64(p.Assists) / float64(totalRounds)
	adrNorm := p.ADR(totalRounds) / 100
	return 0.5 + 0.7*kpr - 0.5*dpr + 0.2*apr + 0.3*adrNorm
}

type RoundResult struct {
	RoundNumber     int
	WinnerTeamIndex int
	WinReason       string
}

type ParseResult struct {
	MapName         string
	DurationSeconds int
	Team0Name       string
	Team1Name       string
	Team0Score      int
	Team1Score      int
	Players         []*PlayerStat
	Rounds          []RoundResult
}

// ParseDemo streams src through demoinfocs-golang, writing a plain-text log
// of kills/rounds/bomb-events/chat to logWriter as it goes (M4), and returns
// the structured per-match stats computed from the same parse pass (M4.5).
//
// demoinfocs-golang panics rather than returning an error for some malformed
// inputs (e.g. a truly empty file — it panics inside NewParser itself, before
// ParseToEnd() is even reached). Since this parses untrusted user uploads,
// any such panic is recovered here and turned into a plain error, so a
// corrupt/truncated demo can never crash the worker — it just fails cleanly.
func ParseDemo(src io.Reader, logWriter io.Writer) (result *ParseResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("demo parser panicked (corrupt or truncated file): %v", r)
		}
	}()

	parser := dem.NewParser(src)
	defer parser.Close()

	state := newParseState()
	registerHandlers(parser, state, logWriter)

	if err := parser.ParseToEnd(); err != nil {
		return nil, fmt.Errorf("parsing demo: %w", err)
	}

	return state.result(parser.CurrentTime()), nil
}

type parseState struct {
	mapName string

	players      map[int]*PlayerStat // keyed by UserID
	teamIndexOf  map[int]int         // UserID -> 0/1, fixed at first live round
	team0Name    string
	team1Name    string
	rounds       []RoundResult
	roundNumber  int
	firstKillGot bool
	matchStarted bool
	rosterKnown  bool
}

func newParseState() *parseState {
	return &parseState{
		players:     map[int]*PlayerStat{},
		teamIndexOf: map[int]int{},
	}
}

func (s *parseState) reset() {
	s.players = map[int]*PlayerStat{}
	s.teamIndexOf = map[int]int{}
	s.team0Name = ""
	s.team1Name = ""
	s.rounds = nil
	s.roundNumber = 0
	s.firstKillGot = false
	s.rosterKnown = false
}

func (s *parseState) result(demoDuration time.Duration) *ParseResult {
	players := make([]*PlayerStat, 0, len(s.players))
	for _, p := range s.players {
		players = append(players, p)
	}

	team0Score, team1Score := 0, 0
	for _, r := range s.rounds {
		if r.WinnerTeamIndex == 0 {
			team0Score++
		} else if r.WinnerTeamIndex == 1 {
			team1Score++
		}
	}

	team0Name, team1Name := s.team0Name, s.team1Name
	if team0Name == "" {
		team0Name = "Team A"
	}
	if team1Name == "" {
		team1Name = "Team B"
	}

	return &ParseResult{
		MapName:         s.mapName,
		DurationSeconds: int(demoDuration.Seconds()),
		Team0Name:       team0Name,
		Team1Name:       team1Name,
		Team0Score:      team0Score,
		Team1Score:      team1Score,
		Players:         players,
		Rounds:          s.rounds,
	}
}

// statFor returns (creating if needed) the accumulator for p, assigning it a
// team_index on first sight — from the fixed match-start roster if known, or
// falling back to the player's current side otherwise (e.g. a mid-match sub).
func (s *parseState) statFor(p *common.Player) *PlayerStat {
	if p == nil {
		return nil
	}
	stat, ok := s.players[p.UserID]
	if !ok {
		stat = &PlayerStat{SteamID64: p.SteamID64, Name: p.Name, TeamIndex: s.teamIndexFor(p)}
		s.players[p.UserID] = stat
	}
	stat.Name = p.Name // keep the most recent name
	return stat
}

func (s *parseState) teamIndexFor(p *common.Player) int {
	if idx, ok := s.teamIndexOf[p.UserID]; ok {
		return idx
	}
	idx := 1
	if p.Team == common.TeamCounterTerrorists {
		idx = 0
	}
	s.teamIndexOf[p.UserID] = idx
	return idx
}

// snapshotRoster fixes team_index for every player currently on each side,
// right after the last MatchStartedChanged — this is what keeps players in
// the same scoreboard column across the halftime side swap.
func (s *parseState) snapshotRoster(parser dem.Parser) {
	participants := parser.GameState().Participants()

	for _, p := range participants.TeamMembers(common.TeamCounterTerrorists) {
		s.teamIndexOf[p.UserID] = 0
		if s.team0Name == "" {
			if tag := p.ClanTag(); tag != "" {
				s.team0Name = tag
			}
		}
	}
	for _, p := range participants.TeamMembers(common.TeamTerrorists) {
		s.teamIndexOf[p.UserID] = 1
		if s.team1Name == "" {
			if tag := p.ClanTag(); tag != "" {
				s.team1Name = tag
			}
		}
	}
	s.rosterKnown = true
}

func registerHandlers(parser dem.Parser, s *parseState, logWriter io.Writer) {
	parser.RegisterNetMessageHandler(func(m *demomsg.CDemoFileHeader) {
		s.mapName = m.GetMapName()
	})

	parser.RegisterEventHandler(func(e events.MatchStartedChanged) {
		if e.NewIsStarted && !e.OldIsStarted {
			s.reset()
			s.matchStarted = true
			s.snapshotRoster(parser)
			fmt.Fprintf(logWriter, "[%s] Match started (map: %s)\n", clock(parser), s.mapName)
		} else if !e.NewIsStarted {
			s.matchStarted = false
		}
	})

	parser.RegisterEventHandler(func(e events.RoundStart) {
		if !s.matchStarted {
			return
		}
		s.roundNumber++
		s.firstKillGot = false
		fmt.Fprintf(logWriter, "[%s] Round %d start\n", clock(parser), s.roundNumber)
	})

	parser.RegisterEventHandler(func(e events.Kill) {
		if !s.matchStarted {
			return
		}

		killerName, victimName := "world", "unknown"
		if e.Killer != nil {
			killerName = e.Killer.Name
			stat := s.statFor(e.Killer)
			stat.Kills++
			if !s.firstKillGot {
				stat.EntryKills++
				s.firstKillGot = true
			}
		}
		if e.Victim != nil {
			victimName = e.Victim.Name
			s.statFor(e.Victim).Deaths++
		}
		if e.Assister != nil {
			s.statFor(e.Assister).Assists++
		}

		weapon := "world"
		if e.Weapon != nil {
			weapon = e.Weapon.Type.String()
		}
		headshot := ""
		if e.IsHeadshot {
			headshot = " (headshot)"
		}
		fmt.Fprintf(logWriter, "[%s] %s [%s] killed %s%s\n", clock(parser), killerName, weapon, victimName, headshot)
	})

	parser.RegisterEventHandler(func(e events.PlayerHurt) {
		if !s.matchStarted || e.Attacker == nil || e.Player == nil {
			return
		}
		if e.Attacker.UserID == e.Player.UserID {
			return // no self-damage credit
		}
		if s.teamIndexFor(e.Attacker) == s.teamIndexFor(e.Player) {
			return // no friendly-fire credit toward ADR
		}
		s.statFor(e.Attacker).DamageTotal += e.HealthDamageTaken
	})

	parser.RegisterEventHandler(func(e events.BombPlanted) {
		if !s.matchStarted {
			return
		}
		name := "unknown"
		if e.Player != nil {
			name = e.Player.Name
		}
		fmt.Fprintf(logWriter, "[%s] Bomb planted by %s (site %c)\n", clock(parser), name, rune(e.Site))
	})

	parser.RegisterEventHandler(func(e events.BombDefused) {
		if !s.matchStarted {
			return
		}
		name := "unknown"
		if e.Player != nil {
			name = e.Player.Name
		}
		fmt.Fprintf(logWriter, "[%s] Bomb defused by %s\n", clock(parser), name)
	})

	parser.RegisterEventHandler(func(e events.ChatMessage) {
		if e.Sender == nil || e.Text == "" {
			return
		}
		fmt.Fprintf(logWriter, "[%s] chat: %s: %s\n", clock(parser), e.Sender.Name, e.Text)
	})

	parser.RegisterEventHandler(func(e events.RoundEnd) {
		if !s.matchStarted {
			return
		}

		winnerIdx := -1
		switch e.Winner {
		case common.TeamCounterTerrorists:
			winnerIdx = 0
		case common.TeamTerrorists:
			winnerIdx = 1
		}
		// If sides have swapped since the initial roster snapshot, the fixed
		// team_index for whichever side just won might not be 0/1 by CT/T
		// directly — resolve it via any known member of the winning side.
		if winnerIdx != -1 {
			if members := parser.GameState().Participants().TeamMembers(e.Winner); len(members) > 0 {
				winnerIdx = s.teamIndexFor(members[0])
			}
		}

		reason := roundEndReason(e.Reason)
		s.rounds = append(s.rounds, RoundResult{RoundNumber: s.roundNumber, WinnerTeamIndex: winnerIdx, WinReason: reason})

		winnerName := "draw"
		switch winnerIdx {
		case 0:
			winnerName = valueOr(s.team0Name, "Team A")
		case 1:
			winnerName = valueOr(s.team1Name, "Team B")
		}
		// e.Message carries Valve's raw, untranslated localization key (e.g.
		// "#SFUI_Notice_Terrorists_Win") rather than human-readable text, so
		// the log line is built from the winner + reason instead of using it.
		fmt.Fprintf(logWriter, "[%s] Round %d end — %s wins (%s)\n", clock(parser), s.roundNumber, winnerName, reason)
	})
}

func valueOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func roundEndReason(r events.RoundEndReason) string {
	switch r {
	case events.RoundEndReasonTargetBombed:
		return "bomb_exploded"
	case events.RoundEndReasonBombDefused:
		return "bomb_defused"
	case events.RoundEndReasonCTWin, events.RoundEndReasonTerroristsWin,
		events.RoundEndReasonTerroristsSurrender, events.RoundEndReasonCTSurrender:
		return "elimination"
	case events.RoundEndReasonTargetSaved:
		return "time_expired"
	default:
		return "elimination"
	}
}

func clock(parser dem.Parser) string {
	d := parser.CurrentTime()
	minutes := int(d.Minutes())
	seconds := int(d.Seconds()) % 60
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}
