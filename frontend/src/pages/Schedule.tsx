import { useState } from 'react'
import type { EventDetail, GameEvent, Series } from '../api'
import { EventSelect, Loaded } from '../components'
import { currentEvent, formatTime, mapsWon, seriesState } from '../events'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000
const stages = { qualifier: 'Qualifier', challenger: 'Challenger', final: 'Final' }

export function Schedule() {
  const events = useLoad<GameEvent[]>('/api/events')
  return (
    <>
      <h1>Schedule and results</h1>
      <Loaded load={events}>
        {(list) => {
          const event = currentEvent(list)
          return event ? <EventSchedule events={list} initial={event.id} /> : <p>No events yet</p>
        }}
      </Loaded>
    </>
  )
}

function EventSchedule({ events, initial }: { events: GameEvent[]; initial: number }) {
  const [eventId, setEventId] = useState(initial)
  const detail = useLoad<EventDetail>(`/api/events/${eventId}`, REFRESH_MS)
  return (
    <>
      <EventSelect events={events} value={eventId} onChange={setEventId} />
      <Loaded load={detail}>
        {({ series }) =>
          series.length === 0 ? <p>No matches scheduled yet</p> : series.map((s) => <MatchCard key={s.id} series={s} />)
        }
      </Loaded>
    </>
  )
}

const stateLabels = { upcoming: 'Upcoming', live: 'Live', finished: 'Finished' }

function MatchCard({ series }: { series: Series }) {
  const state = seriesState(series, Date.now())
  const teams = [
    { id: series.team_a_id, name: series.team_a },
    { id: series.team_b_id, name: series.team_b },
  ]
  return (
    <article className="match" data-state={state}>
      <p>
        {stateLabels[state]}, {stages[series.stage]}, best of {series.best_of}, {series.region},{' '}
        <time dateTime={series.starts_at}>{formatTime(series.starts_at)}</time>
      </p>
      <ul>
        {teams.map((team) => (
          <li key={team.id} data-winner={team.id === series.winner_team_id || undefined}>
            {team.name}: {state === 'upcoming' ? '–' : mapsWon(series, team.id)}
          </li>
        ))}
      </ul>
    </article>
  )
}
