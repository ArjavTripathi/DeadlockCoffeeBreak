// Package deadlock reads match results from the community Deadlock API
// (https://api.deadlock-api.com/docs).
package deadlock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// ErrNotFound means the API does not have the match (yet).
var ErrNotFound = errors.New("match not found in the Deadlock API")

// RateLimitError says how long the API asked us to wait.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("Deadlock API rate limit, retry in %s", e.RetryAfter)
}

// Match is the part of the match metadata we use.
type Match struct {
	ID          int64     `json:"match_id"`
	StartedAt   time.Time `json:"started_at"`
	DurationS   int       `json:"duration_s"`
	WinningSide int       `json:"winning_side"` // 0 or 1
	Players     []Player  `json:"players"`
}

type Player struct {
	AccountID int64 `json:"account_id"`
	Side      int   `json:"side"` // 0 or 1
	HeroID    int   `json:"hero_id"`
	Kills     int   `json:"kills"`
	Deaths    int   `json:"deaths"`
	Assists   int   `json:"assists"`
	Souls     int   `json:"souls"`
}

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{baseURL: baseURL, apiKey: apiKey, http: &http.Client{Timeout: 30 * time.Second}}
}

// maxBody is far above a normal match (a few MB) and stops a runaway response.
const maxBody = 64 << 20

// Match fetches one match by id.
func (c *Client) Match(ctx context.Context, id int64) (*Match, error) {
	url := fmt.Sprintf("%s/v1/matches/%d/metadata", c.baseURL, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if c.apiKey != "" {
		req.Header.Set("X-API-KEY", c.apiKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		seconds, err := strconv.Atoi(res.Header.Get("Retry-After"))
		if err != nil || seconds < 1 {
			seconds = 60
		}
		return nil, &RateLimitError{RetryAfter: time.Duration(seconds) * time.Second}
	default:
		return nil, fmt.Errorf("Deadlock API returned %s", res.Status)
	}
	return decode(io.LimitReader(res.Body, maxBody), id)
}

func decode(r io.Reader, id int64) (*Match, error) {
	// Pointers separate "missing" from zero. Scoring a missing field as 0 would
	// quietly give wrong points.
	var body struct {
		Info struct {
			MatchID     int64 `json:"match_id"`
			StartTime   int64 `json:"start_time"`
			DurationS   int   `json:"duration_s"`
			WinningTeam *int  `json:"winning_team"`
			Players     []struct {
				AccountID int64 `json:"account_id"`
				Team      *int  `json:"team"`
				HeroID    int   `json:"hero_id"`
				Kills     *int  `json:"kills"`
				Deaths    *int  `json:"deaths"`
				Assists   *int  `json:"assists"`
				NetWorth  *int  `json:"net_worth"`
			} `json:"players"`
		} `json:"match_info"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode match %d: %w", id, err)
	}
	info := body.Info
	if info.MatchID != id || info.DurationS <= 0 || info.WinningTeam == nil || len(info.Players) == 0 {
		return nil, fmt.Errorf("match %d: incomplete metadata", id)
	}
	m := &Match{
		ID: id, StartedAt: time.Unix(info.StartTime, 0).UTC(),
		DurationS: info.DurationS, WinningSide: *info.WinningTeam,
	}
	for _, p := range info.Players {
		if p.Team == nil || p.Kills == nil || p.Deaths == nil || p.Assists == nil || p.NetWorth == nil {
			return nil, fmt.Errorf("match %d: account %d has missing stats", id, p.AccountID)
		}
		m.Players = append(m.Players, Player{
			AccountID: p.AccountID, Side: *p.Team, HeroID: p.HeroID,
			Kills: *p.Kills, Deaths: *p.Deaths, Assists: *p.Assists, Souls: *p.NetWorth,
		})
	}
	return m, nil
}
