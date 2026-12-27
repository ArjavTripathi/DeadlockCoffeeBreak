// Package poller fetches the stats of finished maps from the Deadlock API.
package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/deadlock"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

// The API only allows a few requests per hour for matches it has to get from
// Steam, so waits double from 2 minutes up to 30. That is about a day in total.
const (
	firstWait   = 2 * time.Minute
	longestWait = 30 * time.Minute
	maxAttempts = 50
)

// errWrongMatch means the match id belongs to some other match. Retrying
// cannot fix that.
var errWrongMatch = errors.New("this match does not look like this series, check the match id")

type Matches interface {
	Match(ctx context.Context, id int64) (*deadlock.Match, error)
}

type Poller struct {
	Store   *store.Store
	Matches Matches
	Log     *slog.Logger
}

// Run polls until the context ends.
func (p *Poller) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := p.Once(ctx); err != nil && ctx.Err() == nil {
			p.Log.Error("poll failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Once fetches every map that is due.
func (p *Poller) Once(ctx context.Context) error {
	maps, err := p.Store.PendingMaps(ctx)
	if err != nil {
		return err
	}
	for _, m := range maps {
		match, err := p.Matches.Match(ctx, m.MatchID)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var result store.MapResult
		if err == nil {
			result, err = Resolve(m, match)
		}
		if err == nil {
			err = p.Store.SaveFetched(ctx, m, result)
		}
		if err == nil {
			p.Log.Info("saved result", "map", m.String(), "unmatched", len(result.Unmatched))
			continue
		}

		wait := Backoff(m.Attempts)
		var limit *deadlock.RateLimitError
		limited := errors.As(err, &limit)
		if limited {
			wait = max(wait, limit.RetryAfter)
		}
		giveUp := errors.Is(err, errWrongMatch) || m.Attempts+1 >= maxAttempts
		p.Log.Warn("could not get result", "map", m.String(), "error", err, "retry_in", wait, "gave_up", giveUp)
		if err := p.Store.DelayMap(ctx, m, err, wait, giveUp); err != nil {
			return err
		}
		if limited {
			return nil // asking about the other maps now would be refused too
		}
	}
	return nil
}

func Backoff(attempts int) time.Duration {
	return min(firstWait<<min(attempts, 10), longestWait)
}

// Resolve turns a match into a result by looking up its Steam accounts in the
// event's roster. The API knows sides 0 and 1, not team names, so the winner is
// the team whose players were on the winning side.
func Resolve(m store.PendingMap, match *deadlock.Match) (store.MapResult, error) {
	result := store.MapResult{DurationS: match.DurationS}
	votes := make(map[int64]int)
	for _, p := range match.Players {
		entry, ok := m.Roster[p.AccountID]
		if !ok {
			result.Unmatched = append(result.Unmatched, p.AccountID)
			continue
		}
		var opponent int64
		switch entry.TeamID {
		case m.TeamAID:
			opponent = m.TeamBID
		case m.TeamBID:
			opponent = m.TeamAID
		default:
			return result, fmt.Errorf("%w: account %d plays for another team", errWrongMatch, p.AccountID)
		}
		if p.Side == match.WinningSide {
			votes[entry.TeamID]++
		} else {
			votes[opponent]++
		}
		result.Stats = append(result.Stats, store.StatLine{
			PlayerID: entry.PlayerID, Kills: p.Kills, Deaths: p.Deaths, Assists: p.Assists, Souls: p.Souls,
		})
	}
	switch a, b := votes[m.TeamAID], votes[m.TeamBID]; {
	case a > 0 && b > 0:
		return result, fmt.Errorf("%w: teammates are on opposite sides", errWrongMatch)
	case a > 0:
		result.WinnerTeamID = &m.TeamAID
	case b > 0:
		result.WinnerTeamID = &m.TeamBID
	}
	return result, nil
}
