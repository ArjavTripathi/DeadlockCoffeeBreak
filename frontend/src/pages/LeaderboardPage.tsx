import { useState } from 'react'
import { Link } from 'react-router'
import type { GameEvent, Leaderboard, Season, Standing } from '../api'
import { EventSelect, Loaded, Message } from '../components'
import { latestStarted } from '../events'
import { useSession } from '../session'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000

export function LeaderboardPage() {
  const events = useLoad<GameEvent[]>('/api/events')
  return (
    <>
      <h1>Leaderboard</h1>
      <Loaded load={events} name="Events">
        {(list) => {
          const latest = latestStarted(list)
          return latest ? <Boards events={list} initial={latest} /> : <Message title="No events yet" />
        }}
      </Loaded>
    </>
  )
}

function Boards({ events, initial }: { events: GameEvent[]; initial: GameEvent }) {
  const [view, setView] = useState<'weekly' | 'season'>('weekly')
  const [eventId, setEventId] = useState(initial.id)
  const event = events.find((e) => e.id === eventId) ?? initial
  const seasons = useLoad<Season[]>('/api/seasons')
  const season = seasons.data?.find((s) => s.id === event.season_id)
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
      {view === 'weekly' ? (
        <EventSelect events={events} value={event.id} onChange={setEventId} />
      ) : (
        season && <h2>{season.name}</h2>
      )}
      <Loaded load={board} name="Leaderboard">
        {({ final, standings }) => (
          <>
            {final && <p>Final results</p>}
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
  if (standings.length === 0) return <Message title="No lineups yet" />
  return (
    <table className="rows standings">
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
          <tr key={row.user_id} aria-current={row.user_id === you || undefined}>
            <td>
              <span className="rank" data-top={row.rank <= 3 || undefined}>
                {row.rank}
              </span>
            </td>
            <td>
              {lineupEvent === null ? (
                row.username
              ) : (
                <Link to={`/events/${lineupEvent}/lineups/${row.user_id}`}>{row.username}</Link>
              )}
            </td>
            <td>{row.points.toFixed(1)}</td>
            <td>
              <Change places={row.change} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Change({ places }: { places: number | null }) {
  if (!places) return <span className="change">—</span>
  const up = places > 0
  return (
    <span className="change" data-direction={up ? 'up' : 'down'} aria-label={`${up ? 'Up' : 'Down'} ${Math.abs(places)}`}>
      {up ? '▲' : '▼'} {Math.abs(places)}
    </span>
  )
}
