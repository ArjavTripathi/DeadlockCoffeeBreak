package fantasy

import "fmt"

// Rules limit what a lineup may contain.
type Rules struct {
	LineupSize int `json:"lineup_size"`
	MaxPerTeam int `json:"max_per_team"`
	Budget     int `json:"budget"`
}

// Candidate is a player who can be picked in an event.
type Candidate struct {
	TeamID int64
	Price  int
}

// RuleError is a broken rule. Code is stable, so a frontend can switch on it.
type RuleError struct {
	Code    string
	Message string
}

func (e *RuleError) Error() string { return e.Message }

func ruleErrorf(code, format string, args ...any) error {
	return &RuleError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// CheckLineup returns a *RuleError for the first rule the picks break.
func CheckLineup(r Rules, pool map[int64]Candidate, picks []int64) error {
	if len(picks) != r.LineupSize {
		return ruleErrorf("lineup_size", "pick exactly %d players, got %d", r.LineupSize, len(picks))
	}
	seen := make(map[int64]bool, len(picks))
	perTeam := make(map[int64]int)
	cost := 0
	for _, id := range picks {
		player, ok := pool[id]
		if !ok {
			return ruleErrorf("unknown_player", "player %d is not in this event", id)
		}
		if seen[id] {
			return ruleErrorf("duplicate_player", "player %d is picked twice", id)
		}
		seen[id] = true
		cost += player.Price
		perTeam[player.TeamID]++
		if perTeam[player.TeamID] > r.MaxPerTeam {
			return ruleErrorf("team_limit", "pick at most %d players from one team", r.MaxPerTeam)
		}
	}
	if cost > r.Budget {
		return ruleErrorf("over_budget", "lineup costs %d, budget is %d", cost, r.Budget)
	}
	return nil
}
