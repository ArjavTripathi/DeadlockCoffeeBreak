package store

import (
	"context"
	"crypto/sha256"
	"time"
)

type User struct {
	ID        int64  `json:"id"`
	DiscordID string `json:"discord_id"`
	Username  string `json:"username"`
	Avatar    string `json:"avatar"`
}

// SaveUser creates the user on first login and refreshes their name after that.
func (s *Store) SaveUser(ctx context.Context, discordID, username, avatar string) (int64, error) {
	return s.insertID(ctx, `
		INSERT INTO users (discord_id, username, avatar) VALUES ($1, $2, $3)
		ON CONFLICT (discord_id) DO UPDATE SET username = excluded.username, avatar = excluded.avatar
		RETURNING id`, discordID, username, avatar)
}

func (s *Store) CreateSession(ctx context.Context, token string, userID int64, expires time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions VALUES ($1, $2, $3)`, hash(token), userID, expires)
	return translate(err)
}

func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	return one[User](ctx, s, `
		SELECT u.id, u.discord_id, u.username, u.avatar
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hash(token))
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash(token))
	return err
}

// UsersByID looks up many users at once, for leaderboards.
func (s *Store) UsersByID(ctx context.Context, ids []int64) (map[int64]User, error) {
	users, err := list[User](ctx, s, `SELECT id, discord_id, username, avatar FROM users WHERE id = ANY($1)`, ids)
	byID := make(map[int64]User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	return byID, err
}

func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
