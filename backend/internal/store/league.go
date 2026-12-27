package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
)

type Season struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	BestEvents int             `json:"best_events"` // how many of a user's events count
	Weights    fantasy.Weights `json:"weights"`
}

const selectSeason = `SELECT id, name, best_events, kill_points, death_points, assist_points,
	soul_rate_points, advance_bonus FROM seasons`

func scanSeason(row pgx.CollectableRow) (Season, error) {
	var v Season
	w := &v.Weights
	err := row.Scan(&v.ID, &v.Name, &v.BestEvents, &w.Kill, &w.Death, &w.Assist, &w.SoulRate, &w.AdvanceBonus)
	return v, err
}

func (s *Store) Seasons(ctx context.Context) ([]Season, error) {
	rows, err := s.pool.Query(ctx, selectSeason+` ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanSeason)
}

func (s *Store) Season(ctx context.Context, id int64) (Season, error) {
	rows, err := s.pool.Query(ctx, selectSeason+` WHERE id = $1`, id)
	if err != nil {
		return Season{}, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, scanSeason)
	return v, translate(err)
}

func (s *Store) CreateSeason(ctx context.Context, v Season) (int64, error) {
	w := v.Weights
	return s.insertID(ctx, `
		INSERT INTO seasons (name, best_events, kill_points, death_points, assist_points, soul_rate_points, advance_bonus)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		v.Name, v.BestEvents, w.Kill, w.Death, w.Assist, w.SoulRate, w.AdvanceBonus)
}

func (s *Store) UpdateSeason(ctx context.Context, v Season) error {
	w := v.Weights
	return s.execOne(ctx, `
		UPDATE seasons SET name = $2, best_events = $3, kill_points = $4, death_points = $5,
			assist_points = $6, soul_rate_points = $7, advance_bonus = $8 WHERE id = $1`,
		v.ID, v.Name, v.BestEvents, w.Kill, w.Death, w.Assist, w.SoulRate, w.AdvanceBonus)
}

// DeleteSeason removes a season with its events, results and lineups. Teams,
// players and users stay.
func (s *Store) DeleteSeason(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Picks refer to event players, so lineups have to go first.
		if _, err := tx.Exec(ctx, `
			DELETE FROM lineups WHERE event_id IN (SELECT id FROM events WHERE season_id = $1)`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM events WHERE season_id = $1`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM seasons WHERE id = $1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

type Event struct {
	ID         int64     `json:"id"`
	SeasonID   int64     `json:"season_id"`
	Name       string    `json:"name"`
	LocksAt    time.Time `json:"locks_at"`
	Locked     bool      `json:"locked"`
	Finalized  bool      `json:"finalized"` // the results are official
	LineupSize int       `json:"lineup_size"`
	MaxPerTeam int       `json:"max_per_team"`
	Budget     int       `json:"budget"`
}

func (e Event) Rules() fantasy.Rules {
	return fantasy.Rules{LineupSize: e.LineupSize, MaxPerTeam: e.MaxPerTeam, Budget: e.Budget}
}

// Locked uses the database clock, the same one SaveLineup checks.
const selectEvent = `SELECT id, season_id, name, locks_at, clock_timestamp() >= locks_at AS locked,
	finalized, lineup_size, max_per_team, budget FROM events`

func (s *Store) Events(ctx context.Context) ([]Event, error) {
	return list[Event](ctx, s, selectEvent+` ORDER BY locks_at DESC, id DESC`)
}

func (s *Store) SeasonEvents(ctx context.Context, seasonID int64) ([]Event, error) {
	return list[Event](ctx, s, selectEvent+` WHERE season_id = $1 ORDER BY locks_at, id`, seasonID)
}

func (s *Store) Event(ctx context.Context, id int64) (Event, error) {
	return one[Event](ctx, s, selectEvent+` WHERE id = $1`, id)
}

func (s *Store) CreateEvent(ctx context.Context, e Event) (int64, error) {
	return s.insertID(ctx, `
		INSERT INTO events (season_id, name, locks_at, finalized, lineup_size, max_per_team, budget)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		e.SeasonID, e.Name, e.LocksAt, e.Finalized, e.LineupSize, e.MaxPerTeam, e.Budget)
}

func (s *Store) UpdateEvent(ctx context.Context, e Event) error {
	return s.execOne(ctx, `
		UPDATE events SET season_id = $2, name = $3, locks_at = $4, finalized = $5,
			lineup_size = $6, max_per_team = $7, budget = $8 WHERE id = $1`,
		e.ID, e.SeasonID, e.Name, e.LocksAt, e.Finalized, e.LineupSize, e.MaxPerTeam, e.Budget)
}

type Team struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Region string `json:"region"` // NA or EU
}

func (s *Store) Teams(ctx context.Context) ([]Team, error) {
	return list[Team](ctx, s, `SELECT id, name, region FROM teams ORDER BY name`)
}

func (s *Store) CreateTeam(ctx context.Context, t Team) (int64, error) {
	return s.insertID(ctx, `INSERT INTO teams (name, region) VALUES ($1, $2) RETURNING id`, t.Name, t.Region)
}

func (s *Store) UpdateTeam(ctx context.Context, t Team) error {
	return s.execOne(ctx, `UPDATE teams SET name = $2, region = $3 WHERE id = $1`, t.ID, t.Name, t.Region)
}

type Player struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	AccountID *int64 `json:"account_id"` // Steam account; null until linked
}

func (s *Store) Players(ctx context.Context) ([]Player, error) {
	return list[Player](ctx, s, `SELECT id, name, account_id FROM players ORDER BY name`)
}

func (s *Store) CreatePlayer(ctx context.Context, p Player) (int64, error) {
	return s.insertID(ctx, `INSERT INTO players (name, account_id) VALUES ($1, $2) RETURNING id`, p.Name, p.AccountID)
}

func (s *Store) UpdatePlayer(ctx context.Context, p Player) error {
	return s.execOne(ctx, `UPDATE players SET name = $2, account_id = $3 WHERE id = $1`, p.ID, p.Name, p.AccountID)
}

type EventPlayer struct {
	PlayerID int64  `json:"player_id"`
	Name     string `json:"name"`
	TeamID   int64  `json:"team_id"`
	Team     string `json:"team"`
	Region   string `json:"region"`
	Price    int    `json:"price"`
	Picks    int    `json:"-"` // secret until the event locks
}

func (s *Store) EventPlayers(ctx context.Context, eventID int64) ([]EventPlayer, error) {
	return list[EventPlayer](ctx, s, `
		SELECT ep.player_id, p.name, ep.team_id, t.name AS team, t.region, ep.price,
			(SELECT count(*) FROM lineup_picks lp
			 WHERE lp.event_id = ep.event_id AND lp.player_id = ep.player_id) AS picks
		FROM event_players ep
		JOIN players p ON p.id = ep.player_id
		JOIN teams t ON t.id = ep.team_id
		WHERE ep.event_id = $1
		ORDER BY ep.price DESC, p.name`, eventID)
}

// PutEventPlayer adds a player to an event or changes their team or price.
// Lineups that are already saved keep their picks.
func (s *Store) PutEventPlayer(ctx context.Context, eventID, playerID, teamID int64, price int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO event_players (event_id, player_id, team_id, price) VALUES ($1, $2, $3, $4)
		ON CONFLICT (event_id, player_id) DO UPDATE SET team_id = excluded.team_id, price = excluded.price`,
		eventID, playerID, teamID, price)
	return translate(err)
}

func (s *Store) DeleteEventPlayer(ctx context.Context, eventID, playerID int64) error {
	return s.execOne(ctx, `DELETE FROM event_players WHERE event_id = $1 AND player_id = $2`, eventID, playerID)
}

// SaveLineup replaces a user's lineup. The rules are checked in the same
// transaction as the write, and the event row is locked FOR SHARE so that the
// lock time and the rules cannot change in between.
func (s *Store) SaveLineup(ctx context.Context, eventID, userID int64, picks []int64) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var rules fantasy.Rules
		if err := tx.QueryRow(ctx, `
			SELECT lineup_size, max_per_team, budget FROM events WHERE id = $1 FOR SHARE`, eventID,
		).Scan(&rules.LineupSize, &rules.MaxPerTeam, &rules.Budget); err != nil {
			return err
		}

		pool := make(map[int64]fantasy.Candidate)
		rows, err := tx.Query(ctx, `SELECT player_id, team_id, price FROM event_players WHERE event_id = $1`, eventID)
		if err != nil {
			return err
		}
		var id int64
		var c fantasy.Candidate
		if _, err := pgx.ForEachRow(rows, []any{&id, &c.TeamID, &c.Price}, func() error {
			pool[id] = c
			return nil
		}); err != nil {
			return err
		}
		if err := fantasy.CheckLineup(rules, pool, picks); err != nil {
			return err
		}

		var lineupID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO lineups (event_id, user_id) VALUES ($1, $2)
			ON CONFLICT (event_id, user_id) DO UPDATE SET updated_at = now()
			RETURNING id`, eventID, userID).Scan(&lineupID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM lineup_picks WHERE lineup_id = $1`, lineupID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lineup_picks (lineup_id, event_id, player_id)
			SELECT $1, $2, unnest($3::bigint[])`, lineupID, eventID, picks); err != nil {
			return err
		}

		// The lock check comes last: a request that waited for a row lock must
		// not slip in after the deadline. clock_timestamp() is the real time,
		// while now() is when the transaction began.
		var locked bool
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp() >= locks_at FROM events WHERE id = $1`, eventID).Scan(&locked); err != nil {
			return err
		}
		if locked {
			return ErrLocked
		}
		return nil
	})
}

// Lineups maps user ids to their picks for one event.
func (s *Store) Lineups(ctx context.Context, eventID int64) (map[int64][]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT l.user_id, lp.player_id
		FROM lineups l JOIN lineup_picks lp ON lp.lineup_id = l.id
		WHERE l.event_id = $1 ORDER BY l.user_id, lp.player_id`, eventID)
	if err != nil {
		return nil, err
	}
	lineups := make(map[int64][]int64)
	var userID, playerID int64
	_, err = pgx.ForEachRow(rows, []any{&userID, &playerID}, func() error {
		lineups[userID] = append(lineups[userID], playerID)
		return nil
	})
	return lineups, err
}
