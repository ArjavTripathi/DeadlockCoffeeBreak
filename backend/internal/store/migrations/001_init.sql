CREATE TABLE users (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    discord_id   text NOT NULL UNIQUE,
    username     text NOT NULL,
    avatar       text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- Only a hash of the session token is stored, so a leaked database does not
-- hand out working logins.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

-- Scoring weights live on the season. Points are never stored, so changing a
-- weight rescores every event in the season on the next read.
CREATE TABLE seasons (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name              text NOT NULL UNIQUE,
    best_events       int NOT NULL DEFAULT 3 CHECK (best_events > 0),
    kill_points       double precision NOT NULL DEFAULT 2,
    death_points      double precision NOT NULL DEFAULT -1,
    assist_points     double precision NOT NULL DEFAULT 1,
    soul_rate_points  double precision NOT NULL DEFAULT 1, -- per 100 souls per minute
    advance_bonus     double precision NOT NULL DEFAULT 5
);

CREATE TABLE teams (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE
);

CREATE TABLE players (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text NOT NULL UNIQUE,
    account_id bigint UNIQUE CHECK (account_id > 0) -- 32-bit Steam account id
);

-- An event is one weekly Night Shift. NA and EU series share it.
CREATE TABLE events (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id    bigint NOT NULL REFERENCES seasons,
    name         text NOT NULL UNIQUE,
    locks_at     timestamptz NOT NULL,
    finalized    boolean NOT NULL DEFAULT false,
    lineup_size  int NOT NULL DEFAULT 6 CHECK (lineup_size > 0),
    max_per_team int NOT NULL DEFAULT 2 CHECK (max_per_team > 0),
    budget       int NOT NULL DEFAULT 150 CHECK (budget > 0)
);

-- A player's team and price are recorded per event, so a transfer next month
-- cannot change last month's results.
CREATE TABLE event_players (
    event_id  bigint NOT NULL REFERENCES events ON DELETE CASCADE,
    player_id bigint NOT NULL REFERENCES players,
    team_id   bigint NOT NULL REFERENCES teams,
    price     int NOT NULL CHECK (price >= 0),
    PRIMARY KEY (event_id, player_id)
);

CREATE TABLE lineups (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id   bigint NOT NULL REFERENCES events ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (event_id, user_id),
    UNIQUE (id, event_id)
);

CREATE TABLE lineup_picks (
    lineup_id bigint NOT NULL,
    event_id  bigint NOT NULL,
    player_id bigint NOT NULL,
    PRIMARY KEY (lineup_id, player_id),
    FOREIGN KEY (lineup_id, event_id) REFERENCES lineups (id, event_id) ON DELETE CASCADE,
    FOREIGN KEY (event_id, player_id) REFERENCES event_players (event_id, player_id)
);
CREATE INDEX lineup_picks_event_player ON lineup_picks (event_id, player_id);

CREATE TABLE series (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id        bigint NOT NULL REFERENCES events ON DELETE CASCADE,
    region          text NOT NULL CHECK (region IN ('NA', 'EU')),
    stage           text NOT NULL CHECK (stage IN ('qualifier', 'challenger', 'final')),
    best_of         int NOT NULL CHECK (best_of > 0 AND best_of % 2 = 1),
    team_a_id       bigint NOT NULL REFERENCES teams,
    team_b_id       bigint NOT NULL REFERENCES teams,
    starts_at       timestamptz NOT NULL,
    winner_override bigint REFERENCES teams, -- for forfeits
    CHECK (team_a_id <> team_b_id),
    CHECK (winner_override IN (team_a_id, team_b_id))
);
CREATE INDEX series_event ON series (event_id);

-- One map is one Deadlock match.
--   pending: waiting for the Deadlock API (or for someone to enter a match id)
--   done:    every player was matched, or the result was entered by hand
--   review:  saved, but some Steam accounts are not linked to a player
--   failed:  gave up; last_error says why
CREATE TABLE maps (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    series_id          bigint NOT NULL REFERENCES series ON DELETE CASCADE,
    number             int NOT NULL CHECK (number > 0),
    deadlock_match_id  bigint UNIQUE CHECK (deadlock_match_id > 0),
    status             text NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'done', 'review', 'failed')),
    duration_s         int CHECK (duration_s > 0),
    winner_team_id     bigint REFERENCES teams,
    manual_result      boolean NOT NULL DEFAULT false,
    unmatched_accounts bigint[] NOT NULL DEFAULT '{}',
    attempts           int NOT NULL DEFAULT 0,
    next_attempt_at    timestamptz NOT NULL DEFAULT now(),
    last_error         text NOT NULL DEFAULT '',
    UNIQUE (series_id, number)
);

-- Raw stats only. manual rows are never overwritten by the poller.
CREATE TABLE player_stats (
    map_id    bigint NOT NULL REFERENCES maps ON DELETE CASCADE,
    player_id bigint NOT NULL REFERENCES players,
    kills     int NOT NULL CHECK (kills >= 0),
    deaths    int NOT NULL CHECK (deaths >= 0),
    assists   int NOT NULL CHECK (assists >= 0),
    souls     int NOT NULL CHECK (souls >= 0),
    manual    boolean NOT NULL DEFAULT false,
    PRIMARY KEY (map_id, player_id)
);

-- The series winner is derived from its maps unless an admin overrides it.
CREATE VIEW series_winners AS
SELECT s.id AS series_id,
       COALESCE(s.winner_override, (
           SELECT m.winner_team_id
           FROM maps m
           WHERE m.series_id = s.id AND m.winner_team_id IS NOT NULL
           GROUP BY m.winner_team_id
           HAVING count(*) > s.best_of / 2
       )) AS winner_team_id
FROM series s;
