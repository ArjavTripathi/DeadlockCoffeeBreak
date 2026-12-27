// Package fantasy holds the rules of the game. It has no database or HTTP
// code, so every rule can be read and tested on its own.
package fantasy

import (
	"cmp"
	"math"
	"slices"
)

// Weights turn raw stats into points.
type Weights struct {
	Kill         float64 `json:"kill"`
	Death        float64 `json:"death"`
	Assist       float64 `json:"assist"`
	SoulRate     float64 `json:"soul_rate"` // per 100 souls per minute
	AdvanceBonus float64 `json:"advance_bonus"`
}

// MapStats is what one player did on one map.
type MapStats struct {
	PlayerID  int64
	MapID     int64
	SeriesID  int64
	Kills     int
	Deaths    int
	Assists   int
	Souls     int
	DurationS int
	// Advanced is true if this map's series sent the player's team to the next
	// stage. Finals never do.
	Advanced bool
}

// MapScore is one map's contribution to a player's score.
type MapScore struct {
	MapID          int64   `json:"map_id"`
	Kills          int     `json:"kills"`
	Deaths         int     `json:"deaths"`
	Assists        int     `json:"assists"`
	Souls          int     `json:"souls"`
	SoulsPerMinute float64 `json:"souls_per_minute"`
	SoulPoints     float64 `json:"soul_points"` // the part of Points that souls earned
	Points         float64 `json:"points"`
}

// PlayerScore is a player's score for one event.
type PlayerScore struct {
	Maps    []MapScore `json:"maps"`
	Average float64    `json:"average"`
	Bonus   float64    `json:"bonus"`
	Total   float64    `json:"total"`
}

// ScorePlayers scores everyone who played at least one map. A player's total
// is their average per map plus one bonus for each series they advanced from.
// Averaging stops a team that plays more maps from scoring more by default.
func ScorePlayers(w Weights, stats []MapStats) map[int64]PlayerScore {
	scores := make(map[int64]PlayerScore)
	sums := make(map[int64]float64)
	type playerSeries struct{ player, series int64 }
	paid := make(map[playerSeries]bool)

	for _, s := range stats {
		var spm float64
		if s.DurationS > 0 {
			spm = float64(s.Souls) * 60 / float64(s.DurationS)
		}
		soulPoints := w.SoulRate * spm / 100
		points := w.Kill*float64(s.Kills) +
			w.Death*float64(s.Deaths) +
			w.Assist*float64(s.Assists) +
			soulPoints

		score := scores[s.PlayerID]
		score.Maps = append(score.Maps, MapScore{
			MapID: s.MapID, Kills: s.Kills, Deaths: s.Deaths, Assists: s.Assists,
			Souls: s.Souls, SoulsPerMinute: Round(spm), SoulPoints: Round(soulPoints), Points: Round(points),
		})
		key := playerSeries{s.PlayerID, s.SeriesID}
		if s.Advanced && !paid[key] {
			paid[key] = true
			score.Bonus += w.AdvanceBonus
		}
		sums[s.PlayerID] += points
		scores[s.PlayerID] = score
	}

	for id, score := range scores {
		average := sums[id] / float64(len(score.Maps))
		score.Average = Round(average)
		score.Total = Round(average + score.Bonus)
		scores[id] = score
	}
	return scores
}

// LineupPoints adds up each lineup. Lineups maps user ids to player ids.
func LineupPoints(w Weights, stats []MapStats, lineups map[int64][]int64) map[int64]float64 {
	scores := ScorePlayers(w, stats)
	points := make(map[int64]float64, len(lineups))
	for user, picks := range lineups {
		points[user] = 0
		for _, player := range picks {
			points[user] += scores[player].Total
		}
	}
	return points
}

// WithoutLatestSeries drops the stats of the series that comes last in stats,
// which must be in playing order.
func WithoutLatestSeries(stats []MapStats) []MapStats {
	if len(stats) == 0 {
		return nil
	}
	latest := stats[len(stats)-1].SeriesID
	return slices.DeleteFunc(slices.Clone(stats), func(s MapStats) bool { return s.SeriesID == latest })
}

// Standing is one row of a leaderboard.
type Standing struct {
	Rank   int     `json:"rank"`
	UserID int64   `json:"user_id"`
	Points float64 `json:"points"`
}

// Rank orders users by points. Equal points share a rank (1, 1, 3).
func Rank(points map[int64]float64) []Standing {
	table := make([]Standing, 0, len(points))
	for id, p := range points {
		table = append(table, Standing{UserID: id, Points: Round(p)})
	}
	slices.SortFunc(table, func(a, b Standing) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(a.UserID, b.UserID))
	})
	for i := range table {
		table[i].Rank = i + 1
		if i > 0 && table[i].Points == table[i-1].Points {
			table[i].Rank = table[i-1].Rank
		}
	}
	return table
}

// BestSum adds up the n highest scores, so a missed week does not end a season.
func BestSum(scores []float64, n int) float64 {
	sorted := slices.Clone(scores)
	slices.SortFunc(sorted, func(a, b float64) int { return cmp.Compare(b, a) })
	var sum float64
	for _, s := range sorted[:min(n, len(sorted))] {
		sum += s
	}
	return Round(sum)
}

// Round keeps two decimals, which is what the site shows and what ties use.
func Round(x float64) float64 { return math.Round(x*100) / 100 }
