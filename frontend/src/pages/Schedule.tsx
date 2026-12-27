import { useState } from 'react'
import type { EventDetail, GameEvent, Series } from '../api'
import { EventSelect, Initials, Loaded, Message } from '../components'
import { currentEvent, formatTime, mapsWon, seriesState } from '../events'
import { useLoad } from '../useLoad'

const REFRESH_MS = 60_000
const stages = { qualifier: 'Qualifier', challenger: 'Challenger', final: 'Final' }

export function Schedule() {
  const events = useLoad<GameEvent[]>('/api/events')
  return (
    <>
      <h1>Schedule and results</h1>
      <Loaded load={events} name="Events">
        {(list) => {
          const event = currentEvent(list)
          return event ? <EventSchedule events={list} initial={event.id} /> : <Message title="No events yet" />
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
      <Loaded load={detail} name="Results">
        {({ series }) =>
          series.length === 0 ? (
            <Message title="No matches scheduled yet" />
          ) : (
            <div className="grid wide">
              {series.map((s) => (
                <MatchCard key={s.id} series={s} />
              ))}
            </div>
          )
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
    <article className="card match" data-state={state}>
      <div className="match-top">
        <span className="badge">{stateLabels[state]}</span>
        <span>
          {stages[series.stage]} Bo{series.best_of} · {series.region} ·{' '}
          {state === 'live' ? 'Now' : <time dateTime={series.starts_at}>{formatTime(series.starts_at)}</time>}
        </span>
      </div>
      {teams.map((team) => (
        <div
          key={team.id}
          className="side"
          data-result={state === 'finished' ? (team.id === series.winner_team_id ? 'won' : 'lost') : undefined}
        >
          <Initials name={team.name} />
          <span>{team.name}</span>
          <span className="score">{state === 'upcoming' ? '–' : mapsWon(series, team.id)}</span>
        </div>
      ))}
    </article>
  )
}
