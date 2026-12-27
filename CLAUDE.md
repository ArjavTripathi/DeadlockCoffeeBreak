# Deadlock Coffee Break

Fantasy league for Deadlock Night Shift viewers, entered in the hackathon at
https://hackathon.dlns.gg/ (closes January 1, 2027). README.md has the rules and
design, backend/API.md has every endpoint.

## Constraints
- The hackathon allows AI for code only, not for UI, art or other assets. The UI
  follows the two component sheets AJ supplied, which AJ says they checked are
  okay to use. Do not design new visuals. Reuse the existing components, and ask
  AJ when a page needs something the sheets don't show.
- Code quality is judged. Keep it small, readable and tested.
- AJ is learning. Explain design choices briefly instead of only handing over code.

## Layout (backend/)
- `internal/fantasy`: game rules and scoring. Pure functions, no I/O.
- `internal/store`: all SQL. Migrations run at startup; add a new numbered file,
  never edit one that has run.
- `internal/deadlock`: Deadlock API client. `internal/poller`: fetches results.
- `internal/api`: routes, login, JSON. Update API.md when a response changes.
- `internal/demo`: replay of Night Shift #66 to #69, with demo users.

## Layout (frontend/src/)
- `api.ts`: every type and call. `useLoad.ts`: loading, errors and refreshing.
- `lineup.ts`, `events.ts`: logic without React, tested in `logic.test.ts`.
- `components.tsx`, `pages/`, and `styles.css` for the whole look.
- Rule numbers such as the budget always come from the backend.

## Keep true
- Never store points. Calculate them from raw stats.
- Lineups and pick counts stay secret until the event locks.
- The poller never overwrites hand-entered stats.

## Commands
- backend/: `go vet ./... && go test ./...`
- frontend/: `npm test && npm run build`
- Database tests need `TEST_DATABASE_URL`, and they wipe that database.

## Decided by AJ
- Six picks, NA and EU in one event, and all picks lock at the first match in
  either region.
- The default scoring weights and the 150 budget.

## Not settled
- Player prices. AJ has not approved a list yet.
- How soon after a map ends the Deadlock API has it. Old matches work. Test this
  during a live event, with hand entry as the fallback.

## Known about the data
- The Deadlock API has Night Shift matches. #68 NA final was checked: matches
  151622057 and 151652821, `match_mode` 2 (private lobby).
- To find a match id, look for private lobbies in a known player's
  `/v1/players/{account_id}/match-history`. Teams also scrim in private lobbies,
  so check the time and the opponents.

## Next
1. Add the real players, Steam accounts, prices and the next event.
2. Deploy, with the site and API on one domain so the login cookie works.
