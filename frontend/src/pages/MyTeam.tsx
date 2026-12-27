import { useState } from 'react'
import { Link, useParams } from 'react-router'
import type { GameEvent, Lineup } from '../api'
import { EventSelect, Loaded, LogInLink, PointsBreakdown } from '../components'
import { currentEvent } from '../events'
import { useSession } from '../session'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000

export function MyTeam() {
  const session = useSession()
  const events = useLoad<GameEvent[]>('/api/events')
  if (session.error?.code === 'login_required') return <LogInLink />
  return (
    <>
      <h1>My team</h1>
      <Loaded load={session}>
        {() => (
          <Loaded load={events}>
            {(list) => {
              const event = currentEvent(list)
              return event ? <MyLineup events={list} initial={event} /> : <p>No events yet</p>
            }}
          </Loaded>
        )}
      </Loaded>
    </>
  )
}

function MyLineup({ events, initial }: { events: GameEvent[]; initial: GameEvent }) {
  const [eventId, setEventId] = useState(initial.id)
  const event = events.find((e) => e.id === eventId) ?? initial
  const live = event.locked && !event.finalized
  const lineup = useLoad<Lineup>(`/api/events/${event.id}/my-lineup`, live ? REFRESH_MS : undefined)

  return (
    <>
      <EventSelect events={events} value={event.id} onChange={setEventId} />
      {lineup.error?.code === 'not_found' ? (
        <div className="message" data-state="empty">
          <p>No lineup for this event</p>
          {!event.locked && <Link to="/team">Pick your team</Link>}
        </div>
      ) : (
        <Loaded load={lineup}>{(data) => <LineupDetail lineup={data} />}</Loaded>
      )}
    </>
  )
}

/** Another user's lineup, linked from the leaderboard. */
export function LineupPage() {
  const { event, user } = useParams()
  const lineup = useLoad<Lineup>(`/api/events/${event}/lineups/${user}`)
  return (
    <>
      <h1>Lineup</h1>
      <Loaded load={lineup}>{(data) => <LineupDetail lineup={data} />}</Loaded>
    </>
  )
}

function LineupDetail({ lineup }: { lineup: Lineup }) {
  return (
    <>
      <p>
        {lineup.points.toFixed(2)} points, cost ${lineup.cost}
      </p>
      <PointsBreakdown players={lineup.players} />
    </>
  )
}
