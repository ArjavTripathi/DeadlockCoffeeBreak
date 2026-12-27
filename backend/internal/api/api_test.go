package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/api"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/config"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/deadlock"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/demo"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/poller"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

type fakeMatches map[int64]*deadlock.Match

func (f fakeMatches) Match(_ context.Context, id int64) (*deadlock.Match, error) {
	if m, ok := f[id]; ok {
		return m, nil
	}
	return nil, deadlock.ErrNotFound
}

type site struct {
	t       *testing.T
	url     string
	store   *store.Store
	matches fakeMatches
	poller  *poller.Poller
}

// newSite starts the API on an empty schema in TEST_DATABASE_URL.
func newSite(t *testing.T) *site {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set TEST_DATABASE_URL to a throwaway database to run this test")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	db.Close(ctx)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	log := slog.New(slog.DiscardHandler)
	matches := fakeMatches{}
	cfg := config.Config{
		BaseURL: "http://localhost", FrontendURL: "http://localhost:5173",
		DevLogin: true, AdminDiscordIDs: map[string]bool{"dev:admin": true},
	}
	handler, err := api.New(cfg, st, matches, log)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &site{t, srv.URL, st, matches, &poller.Poller{Store: st, Matches: matches, Log: log}}
}

type client struct {
	*site
	http *http.Client
}

func (s *site) login(name string) *client {
	jar, _ := cookiejar.New(nil)
	c := &client{s, &http.Client{Jar: jar}}
	if name != "" {
		c.do("POST", "/auth/dev", map[string]any{"username": name}, 204, nil)
	}
	return c
}

func (c *client) do(method, path string, body any, wantStatus int, into any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.url+path, &buf)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var raw bytes.Buffer
	raw.ReadFrom(res.Body)
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, wantStatus, raw.String())
	}
	if into != nil {
		if err := json.Unmarshal(raw.Bytes(), into); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *client) create(path string, body any) int64 {
	c.t.Helper()
	var out struct{ ID int64 }
	c.do("POST", path, body, 201, &out)
	return out.ID
}

// fails checks both the status and the error code a frontend relies on.
func (c *client) fails(method, path string, body any, status int, code string) {
	c.t.Helper()
	var out struct{ Error struct{ Code string } }
	c.do(method, path, body, status, &out)
	if out.Error.Code != code {
		c.t.Fatalf("%s %s: got code %q, want %q", method, path, out.Error.Code, code)
	}
}

type obj = map[string]any

type standings struct {
	Final     bool
	Standings []struct {
		Rank     int
		Username string
		Points   float64
		Change   *int
	}
}

// week is an event with three teams of two players. Player accounts are 101 to
// 106, and players i and i+1 share a team.
type week struct {
	event   int64
	teams   [3]int64
	players [6]int64
}

func (c *client) newWeek(season int64) week {
	c.t.Helper()
	w := week{event: c.create("/api/admin/events", obj{
		"season_id": season, "name": "Week", "locks_at": time.Now().Add(time.Hour),
		"lineup_size": 3, "max_per_team": 1, "budget": 60,
	})}
	for i := range w.teams {
		w.teams[i] = c.create("/api/admin/teams", obj{"name": fmt.Sprint("Team ", i), "region": "NA"})
	}
	for i := range w.players {
		w.players[i] = c.create("/api/admin/players", obj{"name": fmt.Sprint("Player ", i), "account_id": 101 + i})
		c.do("PUT", fmt.Sprintf("/api/admin/events/%d/players/%d", w.event, w.players[i]),
			obj{"team_id": w.teams[i/2], "price": 20}, 204, nil)
	}
	return w
}

// setLock moves the event's deadline.
func (c *client) setLock(event int64, at time.Time) {
	c.t.Helper()
	c.do("PATCH", fmt.Sprintf("/api/admin/events/%d", event), obj{"locks_at": at}, 204, nil)
}

func TestWeekFromPicksToLeaderboard(t *testing.T) {
	s := newSite(t)
	admin, ann, bob, guest := s.login("admin"), s.login("ann"), s.login("bob"), s.login("")
	season := admin.create("/api/admin/seasons", obj{"name": "S1"})
	w := admin.newWeek(season)
	event := fmt.Sprintf("/api/events/%d", w.event)

	pick := func(i ...int) obj {
		ids := []int64{}
		for _, n := range i {
			ids = append(ids, w.players[n])
		}
		return obj{"player_ids": ids}
	}
	guest.fails("PUT", event+"/my-lineup", pick(0, 2, 4), 401, "login_required")
	ann.fails("POST", "/api/admin/teams", obj{"name": "x", "region": "NA"}, 403, "admin_only")
	ann.fails("PUT", event+"/my-lineup", pick(0, 1, 4), 422, "team_limit")
	ann.fails("GET", event+"/my-lineup", nil, 404, "not_found")
	ann.do("PUT", event+"/my-lineup", pick(1, 3, 5), 200, nil)
	ann.do("PUT", event+"/my-lineup", pick(0, 2, 4), 200, nil) // replaces it
	bob.do("PUT", event+"/my-lineup", pick(1, 3, 5), 200, nil)

	var annUser struct{ ID int64 }
	ann.do("GET", "/api/me", nil, 200, &annUser)
	annLineup := fmt.Sprintf("%s/lineups/%d", event, annUser.ID)
	bob.fails("GET", annLineup, nil, 403, "hidden_until_lock")
	var pool []struct{ Picks *int }
	bob.do("GET", event+"/players", nil, 200, &pool)
	if len(pool) != 6 || pool[0].Picks != nil {
		t.Fatalf("pick counts must be hidden before the lock: %+v", pool)
	}

	// Scheduling a match in the past locks the event.
	series := admin.create(fmt.Sprintf("/api/admin/events/%d/series", w.event), obj{
		"region": "NA", "stage": "challenger", "best_of": 1,
		"team_a_id": w.teams[0], "team_b_id": w.teams[1], "starts_at": time.Now().Add(-time.Minute),
	})
	ann.fails("PUT", event+"/my-lineup", pick(1, 3, 5), 409, "locked")
	bob.do("GET", annLineup, nil, 200, nil)

	// The poller matches Steam accounts to players and works out the winner.
	mapID := admin.create(fmt.Sprintf("/api/admin/series/%d/maps", series), obj{"number": 1, "deadlock_match_id": 555})
	s.matches[555] = &deadlock.Match{ID: 555, DurationS: 600, WinningSide: 1, Players: []deadlock.Player{
		{AccountID: 101, Side: 1, Kills: 10, Deaths: 2, Assists: 4, Souls: 10000}, // 20-2+4+10 = 32, +5 bonus
		{AccountID: 102, Side: 1, Kills: 1, Deaths: 1, Assists: 1, Souls: 10000},  // 2-1+1+10 = 12, +5 bonus
		{AccountID: 103, Side: 0, Kills: 2, Deaths: 6, Assists: 2, Souls: 5000},   // 4-6+2+5 = 5
		{AccountID: 104, Side: 0, Kills: 0, Deaths: 5, Assists: 0, Souls: 5000},   // -5+5 = 0
	}}
	if err := s.poller.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect := func(annPoints, bobPoints float64) {
		t.Helper()
		for _, path := range []string{event + "/leaderboard", fmt.Sprintf("/api/seasons/%d/leaderboard", season)} {
			var table standings
			guest.do("GET", path, nil, 200, &table)
			if len(table.Standings) != 2 || table.Standings[0].Username != "ann" ||
				table.Standings[0].Points != annPoints || table.Standings[1].Points != bobPoints {
				t.Fatalf("%s: got %+v, want ann %v, bob %v", path, table, annPoints, bobPoints)
			}
		}
	}
	expect(42, 17)

	// A correction rescores, and fetching the match again does not undo it.
	admin.do("PUT", fmt.Sprintf("/api/admin/maps/%d/result", mapID), obj{
		"duration_s": 600, "winner_team_id": w.teams[0],
		"stats": []obj{{"player_id": w.players[0], "kills": 11, "deaths": 2, "assists": 4, "souls": 10000}},
	}, 204, nil)
	expect(44, 17)
	admin.do("PUT", fmt.Sprintf("/api/admin/maps/%d/match", mapID), obj{"deadlock_match_id": 555}, 204, nil)
	if err := s.poller.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect(44, 17)

	// New weights rescore old events, because points are never stored.
	admin.do("PATCH", fmt.Sprintf("/api/admin/seasons/%d", season), obj{"weights": obj{"advance_bonus": 0}}, 204, nil)
	expect(39, 12)

	// Bob passes Ann in a second series, so each of them moves one place.
	final := admin.create(fmt.Sprintf("/api/admin/events/%d/series", w.event), obj{
		"region": "NA", "stage": "final", "best_of": 3,
		"team_a_id": w.teams[0], "team_b_id": w.teams[2], "starts_at": time.Now(),
	})
	mapID = admin.create(fmt.Sprintf("/api/admin/series/%d/maps", final), obj{"number": 1})
	admin.do("PUT", fmt.Sprintf("/api/admin/maps/%d/result", mapID), obj{
		"duration_s": 600, "winner_team_id": w.teams[2],
		"stats": []obj{{"player_id": w.players[5], "kills": 50, "deaths": 0, "assists": 0, "souls": 0}},
	}, 204, nil)
	var table standings
	guest.do("GET", event+"/leaderboard", nil, 200, &table)
	for i, want := range []struct {
		name   string
		change int
	}{{"bob", 1}, {"ann", -1}} {
		row := table.Standings[i]
		if row.Username != want.name || row.Change == nil || *row.Change != want.change {
			t.Errorf("place %d: got %+v, want %+v", i+1, row, want)
		}
	}
}

func TestWebsite(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/index.html", []byte("the site"), 0o600)
	os.WriteFile(dir+"/app.js", []byte("code"), 0o600)
	handler, err := api.New(config.Config{FrontendURL: "http://localhost", StaticDir: dir}, nil, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/": "the site", "/leaderboard": "the site", "/app.js": "code"} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 200 || res.Body.String() != want {
			t.Errorf("%s: got %d %q", path, res.Code, res.Body)
		}
	}
	for _, path := range []string{"/api/nope", "/missing.js"} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 404 {
			t.Errorf("%s: got %d, want 404", path, res.Code)
		}
	}
}

func TestPollerProblems(t *testing.T) {
	s := newSite(t)
	admin := s.login("admin")
	w := admin.newWeek(admin.create("/api/admin/seasons", obj{"name": "S1"}))
	series := admin.create(fmt.Sprintf("/api/admin/events/%d/series", w.event), obj{
		"region": "EU", "stage": "final", "best_of": 3,
		"team_a_id": w.teams[0], "team_b_id": w.teams[1], "starts_at": time.Now(),
	})
	maps := fmt.Sprintf("/api/admin/series/%d/maps", series)
	notReady := admin.create(maps, obj{"number": 1, "deadlock_match_id": 1})
	unknown := admin.create(maps, obj{"number": 2, "deadlock_match_id": 2})
	wrong := admin.create(maps, obj{"number": 3, "deadlock_match_id": 3})
	admin.fails("POST", maps, obj{"number": 4}, 409, "conflict")

	s.matches[2] = &deadlock.Match{ID: 2, DurationS: 600, Players: []deadlock.Player{{AccountID: 101}, {AccountID: 999, Side: 1}}}
	s.matches[3] = &deadlock.Match{ID: 3, DurationS: 600, Players: []deadlock.Player{{AccountID: 105}}} // team 2 is not playing
	if err := s.poller.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	for id, status := range map[int64]string{notReady: "pending", unknown: "review", wrong: "failed"} {
		m, err := s.store.Map(t.Context(), id)
		if err != nil || m.Status != status {
			t.Errorf("map %d: got %q (%v), want %q", id, m.Status, err, status)
		}
		if id == unknown && (len(m.UnmatchedAccounts) != 1 || m.UnmatchedAccounts[0] != 999) {
			t.Errorf("unmatched accounts: %v", m.UnmatchedAccounts)
		}
	}
	if due, err := s.store.PendingMaps(t.Context()); err != nil || len(due) != 0 {
		t.Errorf("a missing match should wait before the next try: %v %v", due, err)
	}
}

func TestOtherSitesCannotWrite(t *testing.T) {
	s := newSite(t)
	for origin, want := range map[string]int{"https://evil.example": 403, "http://localhost:5173": 204} {
		req, _ := http.NewRequest("POST", s.url+"/auth/logout", nil)
		req.Header.Set("Origin", origin)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("origin %s: got %d, want %d", origin, res.StatusCode, want)
		}
	}
}

func TestReplaySeason(t *testing.T) {
	s := newSite(t)
	if err := demo.Load(t.Context(), s.store); err != nil {
		t.Fatal(err)
	}
	guest, admin := s.login(""), s.login("admin")
	var seasons []struct {
		ID   int64
		Name string
	}
	guest.do("GET", "/api/seasons", nil, 200, &seasons)
	replay := seasons[1] // newest first, and the practice season is newer
	if !strings.HasPrefix(replay.Name, "Replay") {
		t.Fatalf("got %+v", seasons)
	}

	var table standings
	board := fmt.Sprintf("/api/seasons/%d/leaderboard", replay.ID)
	guest.do("GET", board, nil, 200, &table)
	if !table.Final || len(table.Standings) != 8 {
		t.Fatalf("got %+v", table)
	}
	for _, row := range table.Standings {
		if !strings.HasPrefix(row.Username, "Demo entry") {
			t.Errorf("%q does not look like a demo entry", row.Username)
		}
	}

	admin.do("DELETE", fmt.Sprintf("/api/admin/seasons/%d", replay.ID), nil, 204, nil)
	guest.fails("GET", board, nil, 404, "not_found")
}
