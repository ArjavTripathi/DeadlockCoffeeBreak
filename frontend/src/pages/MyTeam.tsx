import { useState } from 'react'
import { Link, useParams } from 'react-router'
import type { GameEvent, Lineup } from '../api'
import { EventSelect, Loaded, LogInLink, Message, PointsBreakdown } from '../components'
import { currentEvent } from '../events'
import { useSession } from '../session'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000

export function MyTeam() {
  const session = useSession()
  const events = useLoad<GameEvent[]>('/api/events')
  if (session.error?.code === 'login_required') {
    return (
      <>
        <h1>My team</h1>
        <LogInLink />
      </>
    )
  }
  return (
    <>
      <h1>My team</h1>
      <Loaded load={session} name="Your account">
        {() => (
          <Loaded load={events} name="Events">
            {(list) => {
              const event = currentEvent(list)
              return event ? <MyLineup events={list} initial={event} /> : <Message title="No events yet" />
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
        <Message title="No lineup yet">
          {event.locked ? (
            <p>Picks for this event are locked.</p>
          ) : (
            <>
              <p>Pick {event.lineup_size} players before the first match starts.</p>
              <Link className="button primary" to="/team">
                Pick your team
              </Link>
            </>
          )}
        </Message>
      ) : (
        <Loaded load={lineup} name="Lineup">{(data) => <LineupDetail lineup={data} />}</Loaded>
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
      <Loaded load={lineup} name="Lineup">{(data) => <LineupDetail lineup={data} />}</Loaded>
    </>
  )
}

function LineupDetail({ lineup }: { lineup: Lineup }) {
  return (
    <>
      <h2>
        {lineup.points.toFixed(1)} points <small>Averages per map</small>
      </h2>
      <PointsBreakdown players={lineup.players} />
    </>
  )
}
