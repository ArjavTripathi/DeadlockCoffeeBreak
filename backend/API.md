# API

JSON in and out. Times are UTC, RFC 3339. Login is an HTTP-only cookie, so a
frontend on another origin must send `credentials: "include"` and match
`FRONTEND_URL`.

Errors always look like this. Switch on `code`, show `message`:

```json
{"error": {"code": "over_budget", "message": "lineup costs 160, budget is 150"}}
```

| Status | Codes |
|---|---|
| 400 | `bad_request` |
| 401, 403 | `login_required`, `admin_only`, `hidden_until_lock` |
| 404 | `not_found` |
| 409 | `locked`, `conflict` |
| 422 | `lineup_size`, `team_limit`, `over_budget`, `duplicate_player`, `unknown_player` |

## Login

| | |
|---|---|
| `GET /auth/discord/login` | Link the login button here. Ends at `FRONTEND_URL`. |
| `POST /auth/logout` | 204 |
| `POST /auth/dev` | `{"username": "aj"}`. Only with `DEV_LOGIN=true`. |
| `GET /api/me` | The user, or 401. |

```json
{"id": 4, "discord_id": "123", "username": "aj", "avatar": "https://cdn.discordapp.com/...", "admin": false}
```

## Pages

### `GET /api/events`: all events, newest first
```json
[{"id": 2, "season_id": 1, "name": "Night Shift #70", "locks_at": "2026-12-30T17:00:00Z",
  "locked": false, "finalized": false, "lineup_size": 6, "max_per_team": 2, "budget": 150}]
```
Count down to `locks_at`. `finalized` means the results are official.

### `GET /api/events/{id}`: schedule, results and rules
The event above, plus:
```json
{"weights": {"kill": 2, "death": -1, "assist": 1, "soul_rate": 1, "advance_bonus": 5},
 "series": [{"id": 1, "event_id": 1, "region": "NA", "stage": "final", "best_of": 3,
   "team_a_id": 1, "team_a": "YFP", "team_b_id": 2, "team_b": "Cloud9",
   "starts_at": "2026-12-10T02:00:00Z", "winner_team_id": 1,
   "maps": [{"id": 1, "series_id": 1, "number": 1, "deadlock_match_id": null, "status": "done",
     "duration_s": 2280, "winner_team_id": 1, "unmatched_accounts": [], "last_error": ""}]}]}
```
`region` is `NA` or `EU`. `stage` is `qualifier`, `challenger` or `final`. A
map's `status` is `pending`, `done`, `review` or `failed`. Winners and durations
are null until known.

### `GET /api/events/{id}/players`: the team builder's list
```json
[{"player_id": 2, "name": "Goober", "team_id": 1, "team": "YFP", "region": "NA", "price": 30,
  "form": 41.56, "score": null, "picks": null}]
```
`form` is the average points per map in earlier events, or null.
`score` is the same object as in a lineup. `picks`, how many lineups have the
player, is null until the lock.

### `GET /api/events/{id}/my-lineup` (login)
404 if there is none yet.
```json
{"event_id": 1, "user_id": 3, "locked": true, "cost": 116, "points": 119.68,
 "players": [{"player_id": 2, "name": "Goober", "team_id": 1, "team": "YFP", "region": "NA", "price": 30,
   "score": {"average": 41.56, "bonus": 0, "total": 41.56,
     "maps": [{"map_id": 1, "kills": 8, "deaths": 2, "assists": 22, "souls": 47234,
       "souls_per_minute": 1243, "soul_points": 12.43, "points": 48.43}]}}]}
```
`score` is null until the player finishes a map.

### `PUT /api/events/{id}/my-lineup` (login)
`{"player_ids": [1, 2, 3, 4, 5, 6]}`. Replaces the lineup and returns it.

### `GET /api/events/{id}/lineups/{user_id}`
Someone else's lineup, after the lock.

### `GET /api/events/{id}/leaderboard` and `GET /api/seasons/{id}/leaderboard`
```json
{"final": true, "standings": [{"rank": 1, "user_id": 3, "points": 119.68, "username": "aj", "avatar": "", "change": 2}]}
```
`change` is how many places the user moved because of the latest series (event) or
the latest event (season). It is null when there is nothing earlier to compare.

### `GET /api/seasons`: newest first
```json
[{"id": 1, "name": "Season 1", "best_events": 3, "weights": {"kill": 2, "death": -1, "assist": 1, "soul_rate": 1, "advance_bonus": 5}}]
```

## Admin

For users in `ADMIN_DISCORD_IDS`. `POST` returns 201 and `{"id": 1}`. `PUT`,
`PATCH` and `DELETE` return 204. `PATCH` changes only the fields you send.

| Endpoint (under `/api/admin`) | Body |
|---|---|
| `POST /seasons`, `PATCH /seasons/{id}` | `name`, `best_events`, `weights` |
| `DELETE /seasons/{id}` | Also deletes its events, results and lineups. |
| `GET /teams`, `POST /teams`, `PUT /teams/{id}` | `name`, `region` (`NA` or `EU`) |
| `GET /players`, `POST /players`, `PUT /players/{id}` | `name`, `account_id` (32-bit Steam account, or null) |
| `POST /events`, `PATCH /events/{id}` | `season_id`, `name`, `locks_at`, `lineup_size`, `max_per_team`, `budget`, `finalized` |
| `PUT /events/{id}/players/{player_id}` | `team_id`, `price` |
| `DELETE /events/{id}/players/{player_id}` | Refused once someone picked them. |
| `POST /events/{id}/series` | `region`, `stage`, `best_of`, `team_a_id`, `team_b_id`, `starts_at` |
| `PUT /series/{id}/winner` | `team_id`, for a forfeit. Null goes back to counting maps. |
| `DELETE /series/{id}` | |
| `POST /series/{id}/maps` | `number`, `deadlock_match_id` (optional) |
| `PUT /maps/{id}/match` | `deadlock_match_id`. Send the same id to fetch it again. |
| `PUT /maps/{id}/result` | `duration_s`, `winner_team_id`, `stats`: a list of `player_id`, `kills`, `deaths`, `assists`, `souls`. Players you leave out keep their stats. |
| `DELETE /maps/{id}` | For a remake. |
| `GET /maps/review` | Maps that need attention. |
| `GET /deadlock-matches/{id}` | A match straight from the Deadlock API, by Steam account. |
