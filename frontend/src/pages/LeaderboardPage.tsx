import { useState } from 'react'
import { Link } from 'react-router'
import type { GameEvent, Leaderboard, Standing } from '../api'
import { EventSelect, Loaded } from '../components'
import { latestStarted } from '../events'
import { useSession } from '../session'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000

export function LeaderboardPage() {
  const events = useLoad<GameEvent[]>('/api/events')
  return (
    <>
      <h1>Leaderboard</h1>
      <Loaded load={events}>
        {(list) => {
          const latest = latestStarted(list)
          return latest ? <Boards events={list} initial={latest} /> : <p>No events yet</p>
        }}
      </Loaded>
    </>
  )
}

function Boards({ events, initial }: { events: GameEvent[]; initial: GameEvent }) {
  const [view, setView] = useState<'weekly' | 'season'>('weekly')
  const [eventId, setEventId] = useState(initial.id)
  const event = events.find((e) => e.id === eventId) ?? initial
  const live = event.locked && !event.finalized
  const board = useLoad<Leaderboard>(
    view === 'weekly' ? `/api/events/${event.id}/leaderboard` : `/api/seasons/${event.season_id}/leaderboard`,
    live ? REFRESH_MS : undefined,
  )

  return (
    <>
      <div className="tabs">
        <button aria-pressed={view === 'weekly'} onClick={() => setView('weekly')}>
          Weekly
        </button>
        <button aria-pressed={view === 'season'} onClick={() => setView('season')}>
          Season
        </button>
      </div>
      <EventSelect events={events} value={event.id} onChange={setEventId} />
      <Loaded load={board}>
        {({ final, standings }) => (
          <>
            <p>{final ? 'Final results' : 'Results can still change'}</p>
            <StandingsTable
              standings={standings}
              lineupEvent={view === 'weekly' && event.locked ? event.id : null}
            />
          </>
        )}
      </Loaded>
    </>
  )
}

/** With lineupEvent, names link to the lineup that user picked for the event. */
export function StandingsTable({ standings, lineupEvent }: {
  standings: Standing[]
  lineupEvent: number | null
}) {
  const you = useSession().data?.id
  if (standings.length === 0) return <p>No lineups yet</p>
  return (
    <table className="standings">
      <thead>
        <tr>
          <th>Rank</th>
          <th>Username</th>
          <th>Points</th>
          <th>Change</th>
        </tr>
      </thead>
      <tbody>
        {standings.map((row) => (
          <tr key={row.user_id} data-you={row.user_id === you || undefined}>
            <td>{row.rank}</td>
            <td>
              {lineupEvent === null ? (
                row.username
              ) : (
                <Link to={`/events/${lineupEvent}/lineups/${row.user_id}`}>{row.username}</Link>
              )}
              {row.user_id === you && ' (you)'}
            </td>
            <td>{row.points.toFixed(2)}</td>
            <td data-direction={Math.sign(row.change ?? 0)}>{formatChange(row.change)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function formatChange(change: number | null): string {
  if (!change) return '–'
  return change > 0 ? `Up ${change}` : `Down ${-change}`
}
