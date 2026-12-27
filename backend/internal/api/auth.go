package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/config"
	"github.com/ArjavTripathi/DeadlockCoffeeBreak/backend/internal/store"
)

const (
	sessionCookie = "session"
	stateCookie   = "oauth_state"
	sessionLength = 30 * 24 * time.Hour
)

type userHandler func(w http.ResponseWriter, r *http.Request, user store.User) error

func (s *Server) currentUser(r *http.Request) (store.User, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return store.User{}, store.ErrNotFound
	}
	return s.store.SessionUser(r.Context(), cookie.Value)
}

func (s *Server) requireUser(h userHandler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		user, err := s.currentUser(r)
		if errors.Is(err, store.ErrNotFound) {
			return &apiError{http.StatusUnauthorized, "login_required", "log in first"}
		}
		if err != nil {
			return err
		}
		return h(w, r, user)
	}
}

func (s *Server) requireAdmin(h handler) handler {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request, user store.User) error {
		if !s.isAdmin(user) {
			return &apiError{http.StatusForbidden, "admin_only", "admins only"}
		}
		return h(w, r)
	})
}

func (s *Server) isAdmin(u store.User) bool { return s.cfg.AdminDiscordIDs[u.DiscordID] }

func (s *Server) me(w http.ResponseWriter, r *http.Request, user store.User) error {
	return writeJSON(w, http.StatusOK, struct {
		store.User
		Admin bool `json:"admin"`
	}{user, s.isAdmin(user)})
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, age time.Duration) {
	seconds := int(age.Seconds())
	if value == "" {
		seconds = -1 // delete it
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: seconds,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: strings.HasPrefix(s.cfg.BaseURL, "https://"),
	})
}

func (s *Server) logIn(w http.ResponseWriter, r *http.Request, discordID, username, avatar string) error {
	id, err := s.store.SaveUser(r.Context(), discordID, username, avatar)
	if err != nil {
		return err
	}
	token := rand.Text()
	if err := s.store.CreateSession(r.Context(), token, id, time.Now().Add(sessionLength)); err != nil {
		return err
	}
	s.setCookie(w, sessionCookie, token, sessionLength)
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := s.store.DeleteSession(r.Context(), cookie.Value); err != nil {
			return err
		}
	}
	s.setCookie(w, sessionCookie, "", 0)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// devLogin logs in as any name. The route only exists when DEV_LOGIN is on.
// The user's Discord id becomes "dev:<name>", so it can never match a real one.
func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Username string `json:"username"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if body.Username == "" {
		return badRequest("username is required")
	}
	if err := s.logIn(w, r, "dev:"+body.Username, body.Username, ""); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// discord is Discord's OAuth2 authorization code flow:
// https://discord.com/developers/docs/topics/oauth2
type discord struct {
	authorizeURL, tokenURL, userURL     string
	clientID, clientSecret, redirectURL string
	http                                *http.Client
}

func newDiscord(cfg config.Config) discord {
	return discord{
		authorizeURL: "https://discord.com/oauth2/authorize",
		tokenURL:     "https://discord.com/api/oauth2/token",
		userURL:      "https://discord.com/api/users/@me",
		clientID:     cfg.DiscordClientID,
		clientSecret: cfg.DiscordClientSecret,
		redirectURL:  cfg.BaseURL + "/auth/discord/callback",
		http:         &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *Server) discordLogin(w http.ResponseWriter, r *http.Request) error {
	if s.discord.clientID == "" {
		return &apiError{http.StatusNotFound, "not_configured", "Discord login is not configured"}
	}
	// The state proves that the callback belongs to a login this browser began.
	state := rand.Text()
	s.setCookie(w, stateCookie, state, 10*time.Minute)
	query := url.Values{
		"response_type": {"code"}, "scope": {"identify"}, "state": {state},
		"client_id": {s.discord.clientID}, "redirect_uri": {s.discord.redirectURL},
	}
	http.Redirect(w, r, s.discord.authorizeURL+"?"+query.Encode(), http.StatusFound)
	return nil
}

func (s *Server) discordCallback(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie(stateCookie)
	state := r.URL.Query().Get("state")
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
		return badRequest("login expired, try again")
	}
	s.setCookie(w, stateCookie, "", 0)

	code := r.URL.Query().Get("code")
	if code == "" { // the user pressed Cancel
		http.Redirect(w, r, s.cfg.FrontendURL, http.StatusFound)
		return nil
	}
	user, err := s.discord.user(r.Context(), code)
	if err != nil {
		return fmt.Errorf("discord login: %w", err)
	}
	if err := s.logIn(w, r, user.ID, user.name(), user.avatarURL()); err != nil {
		return err
	}
	http.Redirect(w, r, s.cfg.FrontendURL, http.StatusFound)
	return nil
}

type discordUser struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Avatar     string `json:"avatar"`
}

func (u discordUser) name() string {
	if u.GlobalName != "" {
		return u.GlobalName
	}
	return u.Username
}

func (u discordUser) avatarURL() string {
	if u.Avatar == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png", u.ID, u.Avatar)
}

// user trades the one-time code for an access token, and that for the profile.
// The access token is not kept.
func (d discord) user(ctx context.Context, code string) (discordUser, error) {
	var user discordUser
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {d.redirectURL}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return user, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(d.clientID, d.clientSecret)
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := d.do(req, &token); err != nil {
		return user, err
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, d.userURL, nil)
	if err != nil {
		return user, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	if err := d.do(req, &user); err != nil {
		return user, err
	}
	if user.ID == "" {
		return user, errors.New("profile has no id")
	}
	return user, nil
}

func (d discord) do(req *http.Request, into any) error {
	res, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %s", req.URL.Path, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(into)
}
