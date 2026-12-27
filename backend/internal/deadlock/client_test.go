package deadlock

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func serve(t *testing.T, status int, header http.Header, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/matches/42/metadata" || r.Header.Get("X-API-KEY") != "key" {
			t.Errorf("unexpected request %s with key %q", r.URL, r.Header.Get("X-API-KEY"))
		}
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "key")
}

func TestMatch(t *testing.T) {
	c := serve(t, 200, nil, `{"match_info":{"match_id":42,"start_time":1795654611,"duration_s":2393,"winning_team":0,
		"players":[{"account_id":7,"team":0,"hero_id":72,"kills":16,"deaths":8,"assists":22,"net_worth":62191}]}}`)
	m, err := c.Match(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	want := Player{AccountID: 7, HeroID: 72, Kills: 16, Deaths: 8, Assists: 22, Souls: 62191}
	if m.DurationS != 2393 || m.WinningSide != 0 || m.Players[0] != want {
		t.Errorf("got %+v", m)
	}
}

func TestMatchErrors(t *testing.T) {
	if _, err := serve(t, 404, nil, "").Match(context.Background(), 42); !errors.Is(err, ErrNotFound) {
		t.Errorf("404: got %v", err)
	}
	var limit *RateLimitError
	_, err := serve(t, 429, http.Header{"Retry-After": {"90"}}, "").Match(context.Background(), 42)
	if !errors.As(err, &limit) || limit.RetryAfter != 90*time.Second {
		t.Errorf("429: got %v", err)
	}
	missing := `{"match_info":{"match_id":42,"duration_s":10,"winning_team":0,"players":[{"account_id":7,"team":0,"kills":1}]}}`
	if _, err := serve(t, 200, nil, missing).Match(context.Background(), 42); err == nil {
		t.Error("missing stats must be an error, not zeroes")
	}
}
