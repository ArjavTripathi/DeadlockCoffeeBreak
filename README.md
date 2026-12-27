# Deadlock Coffee Break

A free fantasy league for viewers of Deadlock Night Shift. Pick six players
before the event locks, score points from their real match stats, and climb the
weekly and season leaderboards.

The backend is Go and Postgres. The website is React and TypeScript.

## Run it

You need Go 1.27 or newer, Node 22 or newer, and Postgres (`docker compose up -d`
starts one).

```sh
cd backend
cp .env.example .env && set -a && . ./.env && set +a
go run ./cmd/server demo   # optional past events, needs an empty database
go run ./cmd/server        # http://localhost:8080
```

In a second terminal, start the website on http://localhost:5173. It has a test
login next to the Discord button, which production builds leave out.

```sh
cd frontend
npm install
npm run dev
```

To host everything at one address, run `npm run build`, then start the backend
with `STATIC_DIR=../frontend/dist` and `FRONTEND_URL` equal to `BASE_URL`.

Every endpoint and response is in [backend/API.md](backend/API.md).

## Rules

| Rule | Default | Change it on |
|---|---|---|
| Lineup | 6 players, at most 2 from one team | event |
| Budget | 150, with prices set by hand | event |
| Lock | first match of the event, NA or EU | event |
| Points per map | 2 per kill, -1 per death, 1 per assist, 1 per 100 souls per minute | season |
| Event score | average points per map, plus 5 for each series that sends the team to the next stage | season |
| Season score | each user's best 3 events | season |

The champion starts in the final, so it cannot earn the advance bonus. That
gives challengers a small edge over a dominant team. A picked player who never
plays scores 0. Tied users share a rank.

## How it works

`Season → Event → Series → Map → player stats`. NA and EU series belong to the
same event.

- **Points are never stored.** Only raw stats are. Every page calculates points
  from them, so changing a weight or fixing a stat corrects every leaderboard
  at once, and no saved total can go stale.
- **Teams and prices are saved per event.** A transfer does not change old results.
- **The lock uses the database clock,** checked inside the transaction that
  saves the lineup, so a slow request cannot slip in late.
- **A poller fetches stats** from the community
  [Deadlock API](https://api.deadlock-api.com/docs) once an admin enters a match
  id. It waits longer after each failure. Hand-entered stats always win.

## Running an event

1. Create the event, then add its players with their team and price.
2. Add the series. The event locks when the earliest one starts.
3. After each map, add it with its Deadlock match id. Stats arrive by themselves.
4. Check `GET /api/admin/maps/review`. For an unknown Steam account, use
   `GET /api/admin/deadlock-matches/{id}` to see whose stats they are, save the
   account on the player, and send the match id again.
5. If the API does not have the match, enter the result by hand.
6. Set `finalized` on the event.

## Demo data

`server demo` loads Night Shift #66 to #69 as a replay season. The matches and
stats are real. The users are random lineups named "Demo entry". Qualifiers are
left out. It also adds an open practice event. To remove either one, an admin
sends `DELETE /api/admin/seasons/{id}`.

## Tests

```sh
cd backend
go test ./...                                    # rules and API client
TEST_DATABASE_URL=postgres://... go test ./...   # also the full site; WIPES that database
cd ../frontend && npm test
```

## Credits

Match data comes from the [Deadlock API](https://deadlock-api.com). Player names and
rosters were checked with [Deadfrag](https://www.deadfrag.com) and
[DLNS Stats](https://dlns-stats.co.uk).
