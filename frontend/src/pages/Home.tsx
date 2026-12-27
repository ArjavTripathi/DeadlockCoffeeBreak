import { Link } from 'react-router'
import type { GameEvent, Leaderboard } from '../api'
import { Loaded, LockCountdown, Message } from '../components'
import { currentEvent, latestStarted } from '../events'
import { useLoad } from '../useLoad'
import { StandingsTable } from './LeaderboardPage'

const TOP = 5

export function Home() {
  const events = useLoad<GameEvent[]>('/api/events')
  const latest = latestStarted(events.data ?? [])
  const board = useLoad<Leaderboard>(latest ? `/api/events/${latest.id}/leaderboard` : null)

  return (
    <Loaded load={events} name="Events">
      {(list) => {
        const event = currentEvent(list)
        if (!event || !latest) return <Message title="No events yet" />
        return (
          <>
            <section className="stack">
              <h1>{event.name}</h1>
              <LockCountdown event={event} onLock={events.reload} />
              <Link className="button primary" to="/team">
                Pick your team
              </Link>
            </section>
            <section className="stack">
              <h2>{latest.name}</h2>
              <Loaded load={board} name="Leaderboard">
                {({ standings }) => (
                  <StandingsTable
                    standings={standings.slice(0, TOP)}
                    lineupEvent={latest.locked ? latest.id : null}
                  />
                )}
              </Loaded>
              <Link className="button secondary" to="/leaderboard">
                Full leaderboard
              </Link>
            </section>
          </>
        )
      }}
    </Loaded>
  )
}
