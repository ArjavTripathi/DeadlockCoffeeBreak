// Package demo loads sample data for local work.
package demo

import (
	"context"
	"fmt"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

type line struct {
	name                string
	account             int64 // Steam
	price               int
	kills, deaths, asst [2]int
	souls               [2]int
}

// Night Shift #68 NA final, December 10, 2026 UTC: YFP beat Cloud9 2-0. The
// stats are from the Deadlock API. Which account is which player comes from
// matching them to https://www.deadfrag.com/series/933. Prices are made up.
var (
	started   = time.Date(2026, 12, 10, 1, 51, 28, 0, time.UTC)
	matchIDs  = [2]int64{151622057, 151652821}
	durations = [2]int{2351, 2365} // seconds
)

var teams = []struct {
	name    string
	region  string
	players []line
}{
	{"YFP", "NA", []line{
		{"Rocaine", 1822530191, 32, [2]int{7, 6}, [2]int{4, 3}, [2]int{18, 14}, [2]int{53345, 51279}},
		{"Goober", 1285605078, 30, [2]int{8, 4}, [2]int{2, 4}, [2]int{22, 19}, [2]int{48695, 46080}},
		{"Lefaa", 114943410, 27, [2]int{5, 3}, [2]int{3, 4}, [2]int{15, 16}, [2]int{55006, 50334}},
		{"Calculator", 296965803, 27, [2]int{6, 6}, [2]int{3, 4}, [2]int{18, 18}, [2]int{51004, 43906}},
		{"zirbzy", 59313281, 24, [2]int{5, 4}, [2]int{1, 6}, [2]int{21, 16}, [2]int{41374, 42050}},
		{"braeden", 225764206, 22, [2]int{4, 6}, [2]int{6, 3}, [2]int{15, 19}, [2]int{43398, 43905}},
	}},
	{"Cloud9", "NA", []line{
		{"League", 1477660209, 35, [2]int{3, 6}, [2]int{4, 1}, [2]int{7, 7}, [2]int{48749, 49518}},
		{"LOMEIN", 1871021649, 34, [2]int{1, 8}, [2]int{4, 6}, [2]int{10, 10}, [2]int{35252, 37640}},
		{"JonJon", 244109796, 32, [2]int{3, 0}, [2]int{4, 6}, [2]int{6, 10}, [2]int{43191, 39101}},
		{"Zeno", 1730032433, 30, [2]int{4, 5}, [2]int{11, 6}, [2]int{8, 14}, [2]int{31712, 38521}},
		{"AVG", 399289886, 28, [2]int{6, 3}, [2]int{7, 4}, [2]int{7, 12}, [2]int{34710, 43110}},
		{"Saiah", 25821887, 26, [2]int{2, 2}, [2]int{5, 6}, [2]int{9, 8}, [2]int{36200, 37723}},
	}},
}

// Load adds one finished event with real stats and one open event. A third,
// invented team fills the open event, because six picks with at most two per
// team need three teams.
func Load(ctx context.Context, st *store.Store) error {
	if seasons, err := st.Seasons(ctx); err != nil || len(seasons) > 0 {
		if err == nil {
			err = fmt.Errorf("the database already has a season, demo data needs an empty one")
		}
		return err
	}

	weights := fantasy.Weights{Kill: 2, Death: -1, Assist: 1, SoulRate: 1, AdvanceBonus: 5}
	season, err := st.CreateSeason(ctx, store.Season{Name: "Demo season", BestEvents: 3, Weights: weights})
	if err != nil {
		return err
	}
	// The finished event only has two teams, so its lineups are four players.
	past := store.Event{SeasonID: season, Name: "Night Shift #68 (demo)", LineupSize: 4, MaxPerTeam: 2, Budget: 120,
		LocksAt: time.Now().Add(time.Hour)} // moved to the real date below, once lineups are in
	if past.ID, err = st.CreateEvent(ctx, past); err != nil {
		return err
	}
	open := store.Event{SeasonID: season, Name: "Open event (demo)", LineupSize: 6, MaxPerTeam: 2, Budget: 150,
		LocksAt: time.Now().Add(14 * 24 * time.Hour)}
	if open.ID, err = st.CreateEvent(ctx, open); err != nil {
		return err
	}

	var teamIDs []int64
	playerIDs := map[string]int64{}
	var stats [2][]store.StatLine
	for _, team := range teams {
		teamID, err := st.CreateTeam(ctx, store.Team{Name: team.name, Region: team.region})
		if err != nil {
			return err
		}
		teamIDs = append(teamIDs, teamID)
		for _, p := range team.players {
			id, err := addPlayer(ctx, st, store.Player{Name: p.name, AccountID: &p.account}, teamID, p.price, past.ID, open.ID)
			if err != nil {
				return err
			}
			playerIDs[p.name] = id
			for i := range stats {
				stats[i] = append(stats[i], store.StatLine{
					PlayerID: id, Kills: p.kills[i], Deaths: p.deaths[i], Assists: p.asst[i],
					Souls: p.souls[i],
				})
			}
		}
	}
	filler, err := st.CreateTeam(ctx, store.Team{Name: "Demo Team", Region: "EU"})
	if err != nil {
		return err
	}
	for i := range 6 {
		demo := store.Player{Name: fmt.Sprintf("Demo Player %d", i+1)}
		if _, err := addPlayer(ctx, st, demo, filler, 15+2*i, open.ID); err != nil {
			return err
		}
	}

	for user, names := range map[string][]string{
		"demo-value":   {"Goober", "Calculator", "AVG", "Saiah"},
		"demo-cloud9":  {"League", "LOMEIN", "braeden", "zirbzy"},
		"demo-balance": {"Rocaine", "Goober", "AVG", "Saiah"},
	} {
		userID, err := st.SaveUser(ctx, "dev:"+user, user, "")
		if err != nil {
			return err
		}
		var picks []int64
		for _, name := range names {
			picks = append(picks, playerIDs[name])
		}
		if err := st.SaveLineup(ctx, past.ID, userID, picks); err != nil {
			return fmt.Errorf("%s: %w", user, err)
		}
	}

	// Scheduling the series moves the event's lock to its start time.
	series, err := st.CreateSeries(ctx, store.Series{
		EventID: past.ID, Region: "NA", Stage: "final", BestOf: 3, TeamAID: teamIDs[0], TeamBID: teamIDs[1],
		StartsAt: started,
	})
	if err != nil {
		return err
	}
	for i, lines := range stats {
		mapID, err := st.CreateMap(ctx, series, i+1, &matchIDs[i])
		if err != nil {
			return err
		}
		result := store.MapResult{DurationS: durations[i], WinnerTeamID: &teamIDs[0], Stats: lines}
		if err := st.EnterResult(ctx, mapID, result); err != nil {
			return err
		}
	}
	if past, err = st.Event(ctx, past.ID); err != nil {
		return err
	}
	past.Finalized = true
	return st.UpdateEvent(ctx, past)
}

func addPlayer(ctx context.Context, st *store.Store, player store.Player, teamID int64, price int, events ...int64) (int64, error) {
	id, err := st.CreatePlayer(ctx, player)
	if err != nil {
		return 0, err
	}
	for _, event := range events {
		if err := st.PutEventPlayer(ctx, event, id, teamID, price); err != nil {
			return 0, err
		}
	}
	return id, nil
}
