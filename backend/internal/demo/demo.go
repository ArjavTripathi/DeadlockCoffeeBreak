// Package demo loads real past events for local work and for showing the site
// between live events. The matches and stats are real. The users are not, and
// their names say so.
package demo

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

// Night Shift #66 to #69, without the qualifiers that were played on earlier
// days. The stats are from the Deadlock API, the player names from Deadfrag,
// and the lineups are random picks that follow the rules.
//
//go:embed replay.json
var replayJSON []byte

type replay struct {
	Teams   map[string]string `json:"teams"` // name to region
	Players []player          `json:"players"`
	Events  []struct {
		Name    string             `json:"name"`
		Players []int64            `json:"players"` // Steam accounts
		Lineups map[string][]int64 `json:"lineups"`
		Series  []struct {
			Region   string    `json:"region"`
			Stage    string    `json:"stage"`
			BestOf   int       `json:"best_of"`
			TeamA    string    `json:"team_a"`
			TeamB    string    `json:"team_b"`
			StartsAt time.Time `json:"starts_at"`
			Maps     []struct {
				MatchID   int64      `json:"match_id"`
				DurationS int        `json:"duration_s"`
				Winner    string     `json:"winner"`
				Stats     [][5]int64 `json:"stats"` // account, kills, deaths, assists, souls
			} `json:"maps"`
		} `json:"series"`
	} `json:"events"`
}

type player struct {
	Account int64  `json:"account"`
	Name    string `json:"name"`
	Team    string `json:"team"`
	Price   int    `json:"price"`
}

type loader struct {
	st      *store.Store
	teams   map[string]int64 // name to id
	players map[int64]int64  // Steam account to id
	info    map[int64]player // by Steam account
}

// Load fills an empty database with the replay season and one open event for
// trying the team builder.
func Load(ctx context.Context, st *store.Store) error {
	seasons, err := st.Seasons(ctx)
	if err != nil {
		return err
	}
	if len(seasons) > 0 {
		return errors.New("the database already has a season, demo data needs an empty one")
	}
	var data replay
	if err := json.Unmarshal(replayJSON, &data); err != nil {
		return err
	}

	l := loader{st, map[string]int64{}, map[int64]int64{}, map[int64]player{}}
	for name, region := range data.Teams {
		if l.teams[name], err = st.CreateTeam(ctx, store.Team{Name: name, Region: region}); err != nil {
			return err
		}
	}
	var accounts []int64
	for _, p := range data.Players {
		if l.players[p.Account], err = st.CreatePlayer(ctx, store.Player{Name: p.Name, AccountID: &p.Account}); err != nil {
			return err
		}
		l.info[p.Account] = p
		accounts = append(accounts, p.Account)
	}

	season, err := l.season(ctx, "Replay season: Night Shift #66 to #69")
	if err != nil {
		return err
	}
	for i := range data.Events {
		if err := l.replayEvent(ctx, season, &data, i); err != nil {
			return fmt.Errorf("%s: %w", data.Events[i].Name, err)
		}
	}

	practice, err := l.season(ctx, "Practice season (demo)")
	if err != nil {
		return err
	}
	_, err = l.event(ctx, practice, "Practice event (demo)", time.Now().Add(14*24*time.Hour), accounts)
	return err
}

func (l *loader) season(ctx context.Context, name string) (int64, error) {
	weights := fantasy.Weights{Kill: 2, Death: -1, Assist: 1, SoulRate: 1, AdvanceBonus: 5}
	return l.st.CreateSeason(ctx, store.Season{Name: name, BestEvents: 3, Weights: weights})
}

func (l *loader) event(ctx context.Context, season int64, name string, locksAt time.Time, accounts []int64) (int64, error) {
	id, err := l.st.CreateEvent(ctx, store.Event{
		SeasonID: season, Name: name, LocksAt: locksAt, LineupSize: 6, MaxPerTeam: 2, Budget: 150,
	})
	if err != nil {
		return 0, err
	}
	for _, account := range accounts {
		p := l.info[account]
		if err := l.st.PutEventPlayer(ctx, id, l.players[account], l.teams[p.Team], p.Price); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (l *loader) replayEvent(ctx context.Context, season int64, data *replay, index int) error {
	e := data.Events[index]
	// Lineups go in while the event is still open. Adding the series then moves
	// the lock back to when the first match really started.
	id, err := l.event(ctx, season, e.Name, time.Now().Add(time.Hour), e.Players)
	if err != nil {
		return err
	}
	for name, accounts := range e.Lineups {
		user, err := l.st.SaveUser(ctx, "demo:"+name, name, "")
		if err != nil {
			return err
		}
		var picks []int64
		for _, account := range accounts {
			picks = append(picks, l.players[account])
		}
		if err := l.st.SaveLineup(ctx, id, user, picks); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	for _, s := range e.Series {
		seriesID, err := l.st.CreateSeries(ctx, store.Series{
			EventID: id, Region: s.Region, Stage: s.Stage, BestOf: s.BestOf,
			TeamAID: l.teams[s.TeamA], TeamBID: l.teams[s.TeamB], StartsAt: s.StartsAt,
		})
		if err != nil {
			return err
		}
		for i, m := range s.Maps {
			mapID, err := l.st.CreateMap(ctx, seriesID, i+1, &m.MatchID)
			if err != nil {
				return err
			}
			winner := l.teams[m.Winner]
			result := store.MapResult{DurationS: m.DurationS, WinnerTeamID: &winner}
			for _, v := range m.Stats {
				result.Stats = append(result.Stats, store.StatLine{
					PlayerID: l.players[v[0]], Kills: int(v[1]), Deaths: int(v[2]), Assists: int(v[3]), Souls: int(v[4]),
				})
			}
			if err := l.st.EnterResult(ctx, mapID, result); err != nil {
				return err
			}
		}
	}

	event, err := l.st.Event(ctx, id)
	if err != nil {
		return err
	}
	event.Finalized = true
	return l.st.UpdateEvent(ctx, event)
}
