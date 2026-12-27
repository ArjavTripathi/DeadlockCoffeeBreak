# Deadlock Coffee Break

Fantasy league for Deadlock Night Shift viewers, entered in the hackathon at
https://hackathon.dlns.gg/ (closes January 1, 2027). README.md has the rules and
design, backend/API.md has every endpoint.

## Constraints
- AI may write code only. Never generate UI designs, layouts, art, icons or
  other assets: suspected AI use there disqualifies the entry. AJ designs the
  UI. Implement those designs as given, and ask when something is missing.
- Code quality is judged. Keep it small, readable and tested.
- AJ is learning. Explain design choices briefly instead of only handing over code.

## Layout (backend/)
- `internal/fantasy`: game rules and scoring. Pure functions, no I/O.
- `internal/store`: all SQL. Migrations run at startup; add a new numbered file,
  never edit one that has run.
- `internal/deadlock`: Deadlock API client. `internal/poller`: fetches results.
- `internal/api`: routes, login, JSON. Update API.md when a response changes.
- `internal/demo`: sample data.

## Keep true
- Never store points. Calculate them from raw stats.
- Lineups and pick counts stay secret until the event locks.
- The poller never overwrites hand-entered stats.

## Commands (from backend/)
- `go vet ./... && go test ./...`
- Database tests need `TEST_DATABASE_URL`, and they wipe that database.

## Decided by AJ
- Six picks, NA and EU in one event, and all picks lock at the first match in
  either region.
- The default scoring weights and the 150 budget.

## Not settled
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
2. Build the website from AJ's designs, in `frontend/`.
3. Deploy, with the site and API on one domain so the login cookie works.
