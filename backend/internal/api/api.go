// Package api is the HTTP layer: routes, login and JSON.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/config"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/deadlock"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/fantasy"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

type Server struct {
	cfg     config.Config
	store   *store.Store
	matches MatchSource
	log     *slog.Logger
	discord discord
}

// MatchSource looks up a Deadlock match for the admin preview.
type MatchSource interface {
	Match(ctx context.Context, id int64) (*deadlock.Match, error)
}

// New builds the handler for the whole site.
func New(cfg config.Config, st *store.Store, matches MatchSource, log *slog.Logger) (http.Handler, error) {
	s := &Server{cfg: cfg, store: st, matches: matches, log: log, discord: newDiscord(cfg)}
	mux := http.NewServeMux()
	public := func(pattern string, h handler) { mux.Handle(pattern, s.handle(h)) }
	user := func(pattern string, h userHandler) { mux.Handle(pattern, s.handle(s.requireUser(h))) }
	admin := func(pattern string, h handler) { mux.Handle(pattern, s.handle(s.requireAdmin(h))) }

	public("GET /healthz", s.health)
	public("GET /auth/discord/login", s.discordLogin)
	public("GET /auth/discord/callback", s.discordCallback)
	public("POST /auth/logout", s.logout)
	if cfg.DevLogin {
		public("POST /auth/dev", s.devLogin)
	}

	public("GET /api/seasons", s.listSeasons)
	public("GET /api/seasons/{id}/leaderboard", s.seasonLeaderboard)
	public("GET /api/events", s.listEvents)
	public("GET /api/events/{id}", s.getEvent)
	public("GET /api/events/{id}/players", s.eventPlayers)
	public("GET /api/events/{id}/leaderboard", s.eventLeaderboard)
	public("GET /api/events/{id}/lineups/{user}", s.getLineup)

	user("GET /api/me", s.me)
	user("GET /api/events/{id}/my-lineup", s.myLineup)
	user("PUT /api/events/{id}/my-lineup", s.saveMyLineup)

	admin("POST /api/admin/seasons", s.createSeason)
	admin("PATCH /api/admin/seasons/{id}", s.updateSeason)
	admin("DELETE /api/admin/seasons/{id}", s.deleteSeason)
	admin("GET /api/admin/teams", s.listTeams)
	admin("POST /api/admin/teams", s.createTeam)
	admin("PUT /api/admin/teams/{id}", s.updateTeam)
	admin("GET /api/admin/players", s.listPlayers)
	admin("POST /api/admin/players", s.createPlayer)
	admin("PUT /api/admin/players/{id}", s.updatePlayer)
	admin("POST /api/admin/events", s.createEvent)
	admin("PATCH /api/admin/events/{id}", s.updateEvent)
	admin("PUT /api/admin/events/{id}/players/{player}", s.putEventPlayer)
	admin("DELETE /api/admin/events/{id}/players/{player}", s.deleteEventPlayer)
	admin("POST /api/admin/events/{id}/series", s.createSeries)
	admin("PUT /api/admin/series/{id}/winner", s.setSeriesWinner)
	admin("DELETE /api/admin/series/{id}", s.deleteSeries)
	admin("POST /api/admin/series/{id}/maps", s.createMap)
	admin("PUT /api/admin/maps/{id}/match", s.setMapMatch)
	admin("PUT /api/admin/maps/{id}/result", s.enterResult)
	admin("DELETE /api/admin/maps/{id}", s.deleteMap)
	admin("GET /api/admin/maps/review", s.reviewMaps)
	admin("GET /api/admin/deadlock-matches/{id}", s.previewMatch)

	if cfg.StaticDir != "" {
		mux.Handle("GET /", website(cfg.StaticDir))
	}

	// Rejects writes that another website sends with a user's cookie.
	csrf := http.NewCrossOriginProtection()
	if err := csrf.AddTrustedOrigin(cfg.FrontendURL); err != nil {
		return nil, err
	}
	return s.cors(csrf.Handler(mux)), nil
}

// cors lets the frontend call the API when it has its own origin, such as a
// dev server on another port.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if r.Header.Get("Origin") == s.cfg.FrontendURL {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", s.cfg.FrontendURL)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type handler func(w http.ResponseWriter, r *http.Request) error

// apiError is an error whose message is safe to show.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func badRequest(message string) error {
	return &apiError{http.StatusBadRequest, "bad_request", message}
}

// handle runs a handler and turns its error into a JSON response. Unknown
// errors are logged and hidden, since they may contain internals.
func (s *Server) handle(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		err := h(w, r)
		if err == nil {
			return
		}
		e := toAPIError(err)
		if e.status == http.StatusInternalServerError {
			s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		writeJSON(w, e.status, map[string]any{"error": map[string]string{"code": e.code, "message": e.message}})
	})
}

func toAPIError(err error) *apiError {
	var api *apiError
	var rule *fantasy.RuleError
	var conflict *store.ConflictError
	switch {
	case errors.As(err, &api):
		return api
	case errors.As(err, &rule):
		return &apiError{http.StatusUnprocessableEntity, rule.Code, rule.Message}
	case errors.As(err, &conflict):
		return &apiError{http.StatusConflict, "conflict", conflict.Message}
	case errors.Is(err, store.ErrLocked):
		return &apiError{http.StatusConflict, "locked", err.Error()}
	case errors.Is(err, store.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "not found"}
	}
	return &apiError{http.StatusInternalServerError, "internal", "something went wrong"}
}

func writeJSON(w http.ResponseWriter, status int, body any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(body)
}

func readJSON(r *http.Request, into any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return badRequest("invalid JSON body: " + err.Error())
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		return 0, badRequest(name + " must be a positive number")
	}
	return id, nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
