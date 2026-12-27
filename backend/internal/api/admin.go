package api

import (
	"errors"
	"net/http"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/deadlock"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

// Starting values for a new season and event. The weights and the budget are
// guesses to be tuned by replaying past events.
var (
	defaultSeason = store.Season{BestEvents: 3, Weights: fantasy.Weights{
		Kill: 2, Death: -1, Assist: 1, SoulRate: 1, AdvanceBonus: 5,
	}}
	defaultEvent = store.Event{LineupSize: 6, MaxPerTeam: 2, Budget: 150}
)

func created(w http.ResponseWriter, id int64, err error) error {
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func noContent(w http.ResponseWriter, err error) error {
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
	}
	return err
}

func (s *Server) createSeason(w http.ResponseWriter, r *http.Request) error {
	season := defaultSeason // fields missing from the body keep these values
	if err := readJSON(r, &season); err != nil {
		return err
	}
	if season.Name == "" {
		return badRequest("name is required")
	}
	id, err := s.store.CreateSeason(r.Context(), season)
	return created(w, id, err)
}

func (s *Server) updateSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	season, err := s.store.Season(r.Context(), id)
	if err != nil {
		return err
	}
	if err := readJSON(r, &season); err != nil {
		return err
	}
	season.ID = id
	return noContent(w, s.store.UpdateSeason(r.Context(), season))
}

func (s *Server) deleteSeason(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return noContent(w, s.store.DeleteSeason(r.Context(), id))
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request) error {
	teams, err := s.store.Teams(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, teams)
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request) error {
	team, err := readTeam(r)
	if err != nil {
		return err
	}
	id, err := s.store.CreateTeam(r.Context(), team)
	return created(w, id, err)
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	team, err := readTeam(r)
	if err != nil {
		return err
	}
	team.ID = id
	return noContent(w, s.store.UpdateTeam(r.Context(), team))
}

func readTeam(r *http.Request) (store.Team, error) {
	var team store.Team
	if err := readJSON(r, &team); err != nil {
		return team, err
	}
	if team.Name == "" || team.Region == "" {
		return team, badRequest("name and region are required")
	}
	return team, nil
}

func (s *Server) listPlayers(w http.ResponseWriter, r *http.Request) error {
	players, err := s.store.Players(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, players)
}

func readPlayer(r *http.Request) (store.Player, error) {
	var player store.Player
	if err := readJSON(r, &player); err != nil {
		return player, err
	}
	if player.Name == "" {
		return player, badRequest("name is required")
	}
	return player, nil
}

func (s *Server) createPlayer(w http.ResponseWriter, r *http.Request) error {
	player, err := readPlayer(r)
	if err != nil {
		return err
	}
	id, err := s.store.CreatePlayer(r.Context(), player)
	return created(w, id, err)
}

func (s *Server) updatePlayer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	player, err := readPlayer(r)
	if err != nil {
		return err
	}
	player.ID = id
	return noContent(w, s.store.UpdatePlayer(r.Context(), player))
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) error {
	event := defaultEvent
	if err := readJSON(r, &event); err != nil {
		return err
	}
	if event.Name == "" || event.SeasonID == 0 || event.LocksAt.IsZero() {
		return badRequest("name, season_id and locks_at are required")
	}
	id, err := s.store.CreateEvent(r.Context(), event)
	return created(w, id, err)
}

func (s *Server) updateEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	event, err := s.store.Event(r.Context(), id)
	if err != nil {
		return err
	}
	if err := readJSON(r, &event); err != nil {
		return err
	}
	event.ID = id
	return noContent(w, s.store.UpdateEvent(r.Context(), event))
}

func (s *Server) putEventPlayer(w http.ResponseWriter, r *http.Request) error {
	eventID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	playerID, err := pathID(r, "player")
	if err != nil {
		return err
	}
	var body struct {
		TeamID int64 `json:"team_id"`
		Price  *int  `json:"price"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if body.TeamID == 0 || body.Price == nil {
		return badRequest("team_id and price are required")
	}
	return noContent(w, s.store.PutEventPlayer(r.Context(), eventID, playerID, body.TeamID, *body.Price))
}

func (s *Server) deleteEventPlayer(w http.ResponseWriter, r *http.Request) error {
	eventID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	playerID, err := pathID(r, "player")
	if err != nil {
		return err
	}
	return noContent(w, s.store.DeleteEventPlayer(r.Context(), eventID, playerID))
}

func (s *Server) createSeries(w http.ResponseWriter, r *http.Request) error {
	eventID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var series store.Series
	if err := readJSON(r, &series); err != nil {
		return err
	}
	if series.StartsAt.IsZero() {
		return badRequest("starts_at is required")
	}
	series.EventID = eventID
	id, err := s.store.CreateSeries(r.Context(), series)
	return created(w, id, err)
}

func (s *Server) setSeriesWinner(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		TeamID *int64 `json:"team_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	return noContent(w, s.store.SetSeriesWinner(r.Context(), id, body.TeamID))
}

func (s *Server) deleteSeries(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return noContent(w, s.store.DeleteSeries(r.Context(), id))
}

func (s *Server) createMap(w http.ResponseWriter, r *http.Request) error {
	seriesID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		Number  int    `json:"number"`
		MatchID *int64 `json:"deadlock_match_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	id, err := s.store.CreateMap(r.Context(), seriesID, body.Number, body.MatchID)
	return created(w, id, err)
}

// setMapMatch sets or repeats a match id. Repeating it fetches the match
// again, for example after linking a Steam account.
func (s *Server) setMapMatch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		MatchID int64 `json:"deadlock_match_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	return noContent(w, s.store.SetMapMatchID(r.Context(), id, body.MatchID))
}

func (s *Server) enterResult(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var result store.MapResult
	if err := readJSON(r, &result); err != nil {
		return err
	}
	if result.DurationS <= 0 {
		return badRequest("duration_s is required, because souls are scored per minute")
	}
	return noContent(w, s.store.EnterResult(r.Context(), id, result))
}

func (s *Server) deleteMap(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return noContent(w, s.store.DeleteMap(r.Context(), id))
}

func (s *Server) reviewMaps(w http.ResponseWriter, r *http.Request) error {
	maps, err := s.store.ReviewMaps(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, maps)
}

// previewMatch shows a match straight from the Deadlock API. Comparing it with
// the broadcast scoreboard tells an admin which Steam account is which player.
func (s *Server) previewMatch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	match, err := s.matches.Match(r.Context(), id)
	if errors.Is(err, deadlock.ErrNotFound) {
		return &apiError{http.StatusNotFound, "not_found", err.Error()}
	}
	if err != nil {
		return &apiError{http.StatusBadGateway, "deadlock_api", err.Error()}
	}
	return writeJSON(w, http.StatusOK, match)
}
