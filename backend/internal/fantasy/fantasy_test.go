package fantasy

import (
	"errors"
	"testing"
)

var weights = Weights{Kill: 2, Death: -1, Assist: 1, SoulRate: 1, AdvanceBonus: 5}

func TestScorePlayers(t *testing.T) {
	scores := ScorePlayers(weights, []MapStats{
		// 10 kills, 5 deaths, 5 assists at 1000 souls/min: 20 - 5 + 5 + 10 = 30
		{PlayerID: 1, MapID: 1, SeriesID: 1, Kills: 10, Deaths: 5, Assists: 5, Souls: 30000, DurationS: 1800, Advanced: true},
		{PlayerID: 1, MapID: 2, SeriesID: 1, Kills: 0, Deaths: 0, Assists: 0, Souls: 30000, DurationS: 1800, Advanced: true},
		{PlayerID: 2, MapID: 1, SeriesID: 1, Kills: 10, Deaths: 5, Assists: 5, Souls: 30000, DurationS: 1800},
	})
	if s := scores[1]; s.Average != 20 || s.Bonus != 5 || s.Total != 25 {
		t.Errorf("two maps should average and pay one bonus per series: %+v", s)
	}
	if s := scores[2]; s.Total != 30 || len(s.Maps) != 1 || s.Maps[0].SoulPoints != 10 {
		t.Errorf("one map: %+v", s)
	}
	if _, ok := scores[3]; ok {
		t.Error("a player with no maps should have no score")
	}
}

func TestSoulRateIgnoresMatchLength(t *testing.T) {
	scores := ScorePlayers(weights, []MapStats{
		{PlayerID: 1, MapID: 1, Souls: 20000, DurationS: 1200},
		{PlayerID: 2, MapID: 2, Souls: 40000, DurationS: 2400},
	})
	if scores[1].Total != scores[2].Total {
		t.Errorf("same rate, different totals: %v and %v", scores[1].Total, scores[2].Total)
	}
}

func TestRankSharesTies(t *testing.T) {
	table := Rank(map[int64]float64{1: 50, 2: 70, 3: 50, 4: 10})
	want := []Standing{{1, 2, 70}, {2, 1, 50}, {2, 3, 50}, {4, 4, 10}}
	for i, row := range want {
		if table[i] != row {
			t.Errorf("row %d: got %+v, want %+v", i, table[i], row)
		}
	}
}

func TestBestSum(t *testing.T) {
	if got := BestSum([]float64{10, 40, 20, 30}, 3); got != 90 {
		t.Errorf("best 3 of 4: got %v", got)
	}
	if got := BestSum([]float64{10}, 3); got != 10 {
		t.Errorf("fewer events than n: got %v", got)
	}
}

func TestCheckLineup(t *testing.T) {
	rules := Rules{LineupSize: 3, MaxPerTeam: 2, Budget: 60}
	pool := map[int64]Candidate{
		1: {TeamID: 1, Price: 20}, 2: {TeamID: 1, Price: 20}, 3: {TeamID: 1, Price: 10},
		4: {TeamID: 2, Price: 20}, 5: {TeamID: 2, Price: 21},
	}
	tests := []struct {
		name  string
		picks []int64
		code  string
	}{
		{"exactly on budget", []int64{1, 2, 4}, ""},
		{"too few", []int64{1, 2}, "lineup_size"},
		{"too many", []int64{1, 2, 4, 5}, "lineup_size"},
		{"same player twice", []int64{1, 4, 4}, "duplicate_player"},
		{"not in event", []int64{1, 2, 99}, "unknown_player"},
		{"three from one team", []int64{1, 2, 3}, "team_limit"},
		{"one over budget", []int64{1, 2, 5}, "over_budget"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckLineup(rules, pool, tt.picks)
			var rule *RuleError
			if tt.code == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
			} else if !errors.As(err, &rule) || rule.Code != tt.code {
				t.Fatalf("want %s, got %v", tt.code, err)
			}
		})
	}
}
