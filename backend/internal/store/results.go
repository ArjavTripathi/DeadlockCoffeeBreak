package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
)

type Series struct {
	ID           int64     `json:"id"`
	EventID      int64     `json:"event_id"`
	Region       string    `json:"region"` // NA or EU
	Stage        string    `json:"stage"`  // qualifier, challenger or final
	BestOf       int       `json:"best_of"`
	TeamAID      int64     `json:"team_a_id"`
	TeamA        string    `json:"team_a"`
	TeamBID      int64     `json:"team_b_id"`
	TeamB        string    `json:"team_b"`
	StartsAt     time.Time `json:"starts_at"`
	WinnerTeamID *int64    `json:"winner_team_id"`
	Maps         []Map     `json:"maps" db:"-"`
}

type Map struct {
	ID                int64   `json:"id"`
	SeriesID          int64   `json:"series_id"`
	Number            int     `json:"number"`
	DeadlockMatchID   *int64  `json:"deadlock_match_id"`
	Status            string  `json:"status"` // pending, done, review or failed
	DurationS         *int    `json:"duration_s"`
	WinnerTeamID      *int64  `json:"winner_team_id"`
	UnmatchedAccounts []int64 `json:"unmatched_accounts"`
	LastError         string  `json:"last_error"`
}

const selectMap = `SELECT m.id, m.series_id, m.number, m.deadlock_match_id, m.status, m.duration_s,
	m.winner_team_id, m.unmatched_accounts, m.last_error FROM maps m`

// EventSeries returns an event's schedule and results.
func (s *Store) EventSeries(ctx context.Context, eventID int64) ([]Series, error) {
	series, err := list[Series](ctx, s, `
		SELECT s.id, s.event_id, s.region, s.stage, s.best_of, s.team_a_id, a.name AS team_a,
			s.team_b_id, b.name AS team_b, s.starts_at, w.winner_team_id
		FROM series s
		JOIN teams a ON a.id = s.team_a_id
		JOIN teams b ON b.id = s.team_b_id
		JOIN series_winners w ON w.series_id = s.id
		WHERE s.event_id = $1 ORDER BY s.starts_at, s.id`, eventID)
	if err != nil {
		return nil, err
	}
	maps, err := list[Map](ctx, s, selectMap+`
		JOIN series s ON s.id = m.series_id WHERE s.event_id = $1 ORDER BY m.number`, eventID)
	if err != nil {
		return nil, err
	}
	for i := range series {
		series[i].Maps = []Map{}
		for _, m := range maps {
			if m.SeriesID == series[i].ID {
				series[i].Maps = append(series[i].Maps, m)
			}
		}
	}
	return series, nil
}

// CreateSeries schedules a series. Picks lock at the first match, so a series
// that starts before the event's lock time moves the lock earlier.
func (s *Store) CreateSeries(ctx context.Context, v Series) (id int64, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO series (event_id, region, stage, best_of, team_a_id, team_b_id, starts_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			v.EventID, v.Region, v.Stage, v.BestOf, v.TeamAID, v.TeamBID, v.StartsAt).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE events SET locks_at = $2 WHERE id = $1 AND locks_at > $2`, v.EventID, v.StartsAt)
		return err
	})
	return id, err
}

// SetSeriesWinner overrides the derived winner, for a forfeit. Nil removes the
// override.
func (s *Store) SetSeriesWinner(ctx context.Context, id int64, teamID *int64) error {
	return s.execOne(ctx, `UPDATE series SET winner_override = $2 WHERE id = $1`, id, teamID)
}

func (s *Store) DeleteSeries(ctx context.Context, id int64) error {
	return s.execOne(ctx, `DELETE FROM series WHERE id = $1`, id)
}

func (s *Store) CreateMap(ctx context.Context, seriesID int64, number int, matchID *int64) (int64, error) {
	id, err := s.insertID(ctx, `
		INSERT INTO maps (series_id, number, deadlock_match_id)
		SELECT id, $2, $3 FROM series WHERE id = $1 AND $2 <= best_of
		RETURNING id`, seriesID, number, matchID)
	if err == ErrNotFound {
		return 0, &ConflictError{"no such series, or the map number is above its best_of"}
	}
	return id, err
}

// SetMapMatchID points a map at a Deadlock match and queues it for the poller.
// Stats that came from a previous match id are dropped. Hand-entered ones stay.
func (s *Store) SetMapMatchID(ctx context.Context, id int64, matchID int64) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE maps SET deadlock_match_id = $2, status = 'pending', attempts = 0, last_error = '',
				next_attempt_at = now(), unmatched_accounts = '{}',
				duration_s = CASE WHEN manual_result THEN duration_s END,
				winner_team_id = CASE WHEN manual_result THEN winner_team_id END
			WHERE id = $1`, id, matchID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `DELETE FROM player_stats WHERE map_id = $1 AND NOT manual`, id)
		return err
	})
}

// DeleteMap removes a map and its stats, for a remake.
func (s *Store) DeleteMap(ctx context.Context, id int64) error {
	return s.execOne(ctx, `DELETE FROM maps WHERE id = $1`, id)
}

type StatLine struct {
	PlayerID int64 `json:"player_id"`
	Kills    int   `json:"kills"`
	Deaths   int   `json:"deaths"`
	Assists  int   `json:"assists"`
	Souls    int   `json:"souls"`
}

// MapResult is the outcome of one map, from the API or typed in by an admin.
type MapResult struct {
	DurationS    int        `json:"duration_s"`
	WinnerTeamID *int64     `json:"winner_team_id"`
	Stats        []StatLine `json:"stats"`
	// Unmatched lists Steam accounts we could not link to a player.
	Unmatched []int64 `json:"-"`
}

const upsertStats = `
	INSERT INTO player_stats (map_id, player_id, kills, deaths, assists, souls, manual)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	ON CONFLICT (map_id, player_id) DO UPDATE SET kills = excluded.kills, deaths = excluded.deaths,
		assists = excluded.assists, souls = excluded.souls, manual = excluded.manual
	WHERE excluded.manual OR NOT player_stats.manual`

// EnterResult saves a hand-entered result. Only the listed players change, so
// it also works for correcting a single stat line. Polling never undoes it.
func (s *Store) EnterResult(ctx context.Context, mapID int64, r MapResult) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		// The winner must be one of the two teams, and every player must be in
		// the event, or their stats would never count.
		var ok bool
		if err := tx.QueryRow(ctx, `
			SELECT ($2::bigint IS NULL OR $2 IN (s.team_a_id, s.team_b_id))
				AND NOT EXISTS (
					SELECT 1 FROM unnest($3::bigint[]) AS p(id)
					WHERE NOT EXISTS (SELECT 1 FROM event_players ep
						WHERE ep.event_id = s.event_id AND ep.player_id = p.id
							AND ep.team_id IN (s.team_a_id, s.team_b_id)))
			FROM maps m JOIN series s ON s.id = m.series_id WHERE m.id = $1 FOR UPDATE OF m`,
			mapID, r.WinnerTeamID, playerIDs(r.Stats)).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return &ConflictError{"the winner and every player must belong to one of the two teams"}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE maps SET duration_s = $2, winner_team_id = $3, status = 'done', manual_result = true, last_error = ''
			WHERE id = $1`, mapID, r.DurationS, r.WinnerTeamID); err != nil {
			return err
		}
		return saveStats(ctx, tx, mapID, r.Stats, true)
	})
}

func playerIDs(stats []StatLine) []int64 {
	ids := make([]int64, len(stats))
	for i, line := range stats {
		ids[i] = line.PlayerID
	}
	return ids
}

func saveStats(ctx context.Context, tx pgx.Tx, mapID int64, stats []StatLine, manual bool) error {
	for _, l := range stats {
		if _, err := tx.Exec(ctx, upsertStats, mapID, l.PlayerID, l.Kills, l.Deaths, l.Assists, l.Souls, manual); err != nil {
			return err
		}
	}
	return nil
}

// PendingMap is a map whose stats should be fetched now.
type PendingMap struct {
	ID       int64
	MatchID  int64
	Attempts int
	TeamAID  int64
	TeamBID  int64
	// Roster is every linked player in the event, by Steam account.
	Roster map[int64]RosterEntry `db:"-"`
}

type RosterEntry struct {
	PlayerID int64
	TeamID   int64
}

func (s *Store) PendingMaps(ctx context.Context) ([]PendingMap, error) {
	maps, err := list[PendingMap](ctx, s, `
		SELECT m.id, m.deadlock_match_id AS match_id, m.attempts, s.team_a_id, s.team_b_id
		FROM maps m JOIN series s ON s.id = m.series_id
		WHERE m.status = 'pending' AND m.deadlock_match_id IS NOT NULL AND m.next_attempt_at <= now()
		ORDER BY m.next_attempt_at`)
	if err != nil {
		return nil, err
	}
	for i := range maps {
		rows, err := s.pool.Query(ctx, `
			SELECT p.account_id, ep.player_id, ep.team_id
			FROM maps m JOIN series s ON s.id = m.series_id
			JOIN event_players ep ON ep.event_id = s.event_id
			JOIN players p ON p.id = ep.player_id
			WHERE m.id = $1 AND p.account_id IS NOT NULL`, maps[i].ID)
		if err != nil {
			return nil, err
		}
		roster := make(map[int64]RosterEntry)
		var account int64
		var entry RosterEntry
		if _, err := pgx.ForEachRow(rows, []any{&account, &entry.PlayerID, &entry.TeamID}, func() error {
			roster[account] = entry
			return nil
		}); err != nil {
			return nil, err
		}
		maps[i].Roster = roster
	}
	return maps, nil
}

// SaveFetched stores what the poller got. It does nothing if an admin changed
// the map while the request was running.
func (s *Store) SaveFetched(ctx context.Context, m PendingMap, r MapResult) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		status := "done"
		if len(r.Unmatched) > 0 || r.WinnerTeamID == nil {
			status = "review"
		}
		unmatched := append([]int64{}, r.Unmatched...)
		tag, err := tx.Exec(ctx, `
			UPDATE maps SET status = $3, unmatched_accounts = $4, last_error = '',
				duration_s = CASE WHEN manual_result THEN duration_s ELSE $5 END,
				winner_team_id = CASE WHEN manual_result THEN winner_team_id ELSE $6 END
			WHERE id = $1 AND deadlock_match_id = $2 AND status = 'pending'`,
			m.ID, m.MatchID, status, unmatched, r.DurationS, r.WinnerTeamID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return saveStats(ctx, tx, m.ID, r.Stats, false)
	})
}

// DelayMap records a failed fetch and when to try again.
func (s *Store) DelayMap(ctx context.Context, m PendingMap, cause error, wait time.Duration, giveUp bool) error {
	status := "pending"
	if giveUp {
		status = "failed"
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE maps SET status = $3, attempts = attempts + 1, last_error = $4,
			next_attempt_at = now() + make_interval(secs => $5)
		WHERE id = $1 AND deadlock_match_id = $2 AND status = 'pending'`,
		m.ID, m.MatchID, status, cause.Error(), wait.Seconds())
	return err
}

// EventStats returns the raw stats of every map in an event, oldest first.
func (s *Store) EventStats(ctx context.Context, eventID int64) ([]fantasy.MapStats, error) {
	return list[fantasy.MapStats](ctx, s, statsQuery+` WHERE e.id = $1 ORDER BY s.starts_at, s.id, m.number`, eventID)
}

// EarlierStats returns stats from the same season's events that locked before
// this one, for showing a player's form.
func (s *Store) EarlierStats(ctx context.Context, eventID int64) ([]fantasy.MapStats, error) {
	return list[fantasy.MapStats](ctx, s, statsQuery+`
		JOIN events cur ON cur.id = $1
		WHERE e.season_id = cur.season_id AND e.locks_at < cur.locks_at ORDER BY m.id`, eventID)
}

const statsQuery = `
	SELECT ps.player_id, ps.map_id, m.series_id, ps.kills, ps.deaths, ps.assists, ps.souls,
		COALESCE(m.duration_s, 0) AS duration_s,
		s.stage <> 'final' AND COALESCE(w.winner_team_id = ep.team_id, false) AS advanced
	FROM player_stats ps
	JOIN maps m ON m.id = ps.map_id
	JOIN series s ON s.id = m.series_id
	JOIN series_winners w ON w.series_id = s.id
	JOIN events e ON e.id = s.event_id
	JOIN event_players ep ON ep.event_id = e.id AND ep.player_id = ps.player_id`

// ReviewMaps lists maps that need an admin.
func (s *Store) ReviewMaps(ctx context.Context) ([]Map, error) {
	return list[Map](ctx, s, selectMap+` WHERE m.status IN ('review', 'failed') OR m.last_error <> '' ORDER BY m.id DESC`)
}

// Map returns one map.
func (s *Store) Map(ctx context.Context, id int64) (Map, error) {
	return one[Map](ctx, s, selectMap+` WHERE m.id = $1`, id)
}

func (m PendingMap) String() string { return fmt.Sprintf("map %d (match %d)", m.ID, m.MatchID) }
