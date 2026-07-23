ALTER TABLE demos ADD COLUMN duration_seconds INT;
ALTER TABLE demos ADD COLUMN team0_name TEXT NOT NULL DEFAULT 'Team A';
ALTER TABLE demos ADD COLUMN team0_score SMALLINT;
ALTER TABLE demos ADD COLUMN team1_name TEXT NOT NULL DEFAULT 'Team B';
ALTER TABLE demos ADD COLUMN team1_score SMALLINT;

CREATE TABLE demo_players (
    demo_id      UUID NOT NULL REFERENCES demos(id) ON DELETE CASCADE,
    steam_id64   BIGINT NOT NULL,
    player_name  TEXT NOT NULL,
    team_index   SMALLINT NOT NULL CHECK (team_index IN (0, 1)),
    kills        INT NOT NULL,
    deaths       INT NOT NULL,
    assists      INT NOT NULL,
    damage_total INT NOT NULL,
    adr          NUMERIC(6, 1) NOT NULL,
    rating_approx NUMERIC(4, 2),
    entry_kills  INT NOT NULL DEFAULT 0,
    is_uploader  BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (demo_id, steam_id64)
);

CREATE TABLE demo_rounds (
    demo_id           UUID NOT NULL REFERENCES demos(id) ON DELETE CASCADE,
    round_number      SMALLINT NOT NULL,
    winner_team_index SMALLINT CHECK (winner_team_index IN (0, 1)),
    win_reason        TEXT NOT NULL CHECK (win_reason IN ('elimination', 'bomb_exploded', 'bomb_defused', 'time_expired')),
    PRIMARY KEY (demo_id, round_number)
);
