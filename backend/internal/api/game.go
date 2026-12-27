package api

import (
	"net/http"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

func (s *Server) listSeasons(w http.ResponseWriter, r *http.Request) error {
	seasons, err := s.store.Seasons(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, seasons)
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) error {
	events, err := s.store.Events(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, events)
}

type eventDetail struct {
	store.Event
	Weights fantasy.Weights `json:"weights"`
	Series  []store.Series  `json:"series"`
}

func (s *Server) getEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	event, season, err := s.eventAndSeason(r, id)
	if err != nil {
		return err
	}
	series, err := s.store.EventSeries(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, eventDetail{event, season.Weights, series})
}

func (s *Server) eventAndSeason(r *http.Request, id int64) (store.Event, store.Season, error) {
	event, err := s.store.Event(r.Context(), id)
	if err != nil {
		return event, store.Season{}, err
	}
	season, err := s.store.Season(r.Context(), event.SeasonID)
	return event, season, err
}

type poolPlayer struct {
	store.EventPlayer
	// Form is the average points per map in the season's earlier events.
	Form  *float64             `json:"form"`
	Score *fantasy.PlayerScore `json:"score"`
	Picks *int                 `json:"picks"`
}

func (s *Server) eventPlayers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	event, season, err := s.eventAndSeason(r, id)
	if err != nil {
		return err
	}
	players, err := s.store.EventPlayers(r.Context(), id)
	if err != nil {
		return err
	}
	current, err := s.store.EventStats(r.Context(), id)
	if err != nil {
		return err
	}
	earlier, err := s.store.EarlierStats(r.Context(), id)
	if err != nil {
		return err
	}
	scores := fantasy.ScorePlayers(season.Weights, current)
	form := fantasy.ScorePlayers(season.Weights, earlier)

	out := make([]poolPlayer, 0, len(players))
	for _, p := range players {
		row := poolPlayer{EventPlayer: p}
		if f, ok := form[p.PlayerID]; ok {
			row.Form = &f.Average
		}
		if score, ok := scores[p.PlayerID]; ok {
			row.Score = &score
		}
		if event.Locked { // earlier, this would show what others are picking
			row.Picks = &p.Picks
		}
		out = append(out, row)
	}
	return writeJSON(w, http.StatusOK, out)
}

type standing struct {
	fantasy.Standing
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

func (s *Server) writeLeaderboard(w http.ResponseWriter, r *http.Request, points map[int64]float64, final bool) error {
	ids := make([]int64, 0, len(points))
	for id := range points {
		ids = append(ids, id)
	}
	users, err := s.store.UsersByID(r.Context(), ids)
	if err != nil {
		return err
	}
	table := make([]standing, 0, len(points))
	for _, row := range fantasy.Rank(points) {
		user := users[row.UserID]
		table = append(table, standing{row, user.Username, user.Avatar})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"final": final, "standings": table})
}

// lineupPoints returns each user's lineup total for one event.
func (s *Server) lineupPoints(r *http.Request, eventID int64, weights fantasy.Weights) (map[int64]float64, error) {
	lineups, err := s.store.Lineups(r.Context(), eventID)
	if err != nil {
		return nil, err
	}
	stats, err := s.store.EventStats(r.Context(), eventID)
	if err != nil {
		return nil, err
	}
	scores := fantasy.ScorePlayers(weights, stats)
	points := make(map[int64]float64, len(lineups))
	for user, picks := range lineups {
		points[user] = 0
		for _, player := range picks {
			points[user] += scores[player].Total
		}
	}
	return points, nil
}

func (s *Server) eventLeaderboard(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	event, season, err := s.eventAndSeason(r, id)
	if err != nil {
		return err
	}
	points, err := s.lineupPoints(r, id, season.Weights)
	if err != nil {
		return err
	}
	return s.writeLeaderboard(w, r, points, event.Finalized)
}

func (s *Server) seasonLeaderboard(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	season, err := s.store.Season(r.Context(), id)
	if err != nil {
		return err
	}
	events, err := s.store.SeasonEvents(r.Context(), id)
	if err != nil {
		return err
	}
	weekly := make(map[int64][]float64)
	final := len(events) > 0
	for _, event := range events {
		final = final && event.Finalized
		if !event.Locked {
			continue
		}
		points, err := s.lineupPoints(r, event.ID, season.Weights)
		if err != nil {
			return err
		}
		for user, p := range points {
			weekly[user] = append(weekly[user], p)
		}
	}
	totals := make(map[int64]float64, len(weekly))
	for user, scores := range weekly {
		totals[user] = fantasy.BestSum(scores, season.BestEvents)
	}
	return s.writeLeaderboard(w, r, totals, final)
}

type lineup struct {
	EventID int64        `json:"event_id"`
	UserID  int64        `json:"user_id"`
	Locked  bool         `json:"locked"`
	Cost    int          `json:"cost"`
	Points  float64      `json:"points"`
	Players []lineupPick `json:"players"`
}

type lineupPick struct {
	store.EventPlayer
	Score *fantasy.PlayerScore `json:"score"` // null until they finish a map
}

func (s *Server) getLineup(w http.ResponseWriter, r *http.Request) error {
	userID, err := pathID(r, "user")
	if err != nil {
		return err
	}
	return s.writeLineup(w, r, userID, false)
}

func (s *Server) myLineup(w http.ResponseWriter, r *http.Request, user store.User) error {
	return s.writeLineup(w, r, user.ID, true)
}

func (s *Server) writeLineup(w http.ResponseWriter, r *http.Request, userID int64, own bool) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	event, season, err := s.eventAndSeason(r, id)
	if err != nil {
		return err
	}
	if !own && !event.Locked {
		return &apiError{http.StatusForbidden, "hidden_until_lock", "lineups are hidden until the event locks"}
	}
	lineups, err := s.store.Lineups(r.Context(), id)
	if err != nil {
		return err
	}
	picks, ok := lineups[userID]
	if !ok {
		return store.ErrNotFound
	}
	players, err := s.store.EventPlayers(r.Context(), id)
	if err != nil {
		return err
	}
	stats, err := s.store.EventStats(r.Context(), id)
	if err != nil {
		return err
	}
	scores := fantasy.ScorePlayers(season.Weights, stats)
	picked := make(map[int64]bool, len(picks))
	for _, p := range picks {
		picked[p] = true
	}
	out := lineup{EventID: id, UserID: userID, Locked: event.Locked, Players: []lineupPick{}}
	for _, p := range players {
		if !picked[p.PlayerID] {
			continue
		}
		pick := lineupPick{EventPlayer: p}
		if score, ok := scores[p.PlayerID]; ok {
			pick.Score = &score
			out.Points += score.Total
		}
		out.Cost += p.Price
		out.Players = append(out.Players, pick)
	}
	out.Points = fantasy.Round(out.Points)
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) saveMyLineup(w http.ResponseWriter, r *http.Request, user store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		PlayerIDs []int64 `json:"player_ids"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if err := s.store.SaveLineup(r.Context(), id, user.ID, body.PlayerIDs); err != nil {
		return err
	}
	return s.writeLineup(w, r, user.ID, true)
}
