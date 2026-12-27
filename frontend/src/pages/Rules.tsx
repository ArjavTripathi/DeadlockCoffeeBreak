import type { EventDetail, GameEvent, Season } from '../api'
import { Loaded, Message } from '../components'
import { currentEvent } from '../events'
import { useLoad } from '../useLoad'

export function Rules() {
  const events = useLoad<GameEvent[]>('/api/events')
  const current = currentEvent(events.data ?? [])
  const detail = useLoad<EventDetail>(current ? `/api/events/${current.id}` : null)
  const seasons = useLoad<Season[]>('/api/seasons')
  return (
    <>
      <h1>Rules</h1>
      <Loaded load={events} name="Rules">
        {(list) =>
          list.length === 0 ? (
            <Message title="No events yet" />
          ) : (
            <Loaded load={detail} name="Rules">
              {(event) => (
                <Loaded load={seasons} name="Rules">
                  {(all) => <RulesText event={event} season={all.find((s) => s.id === event.season_id)} />}
                </Loaded>
              )}
            </Loaded>
          )
        }
      </Loaded>
    </>
  )
}

// The numbers come from the event, so this page cannot disagree with the scoring.
function RulesText({ event, season }: { event: EventDetail; season: Season | undefined }) {
  const w = event.weights
  return (
    <ol className="grid wide rules">
      <li className="card">
        <h3>Lineup</h3>
        <p>
          Pick {event.lineup_size} players for at most ${event.budget}, with no more than {event.max_per_team} from one
          team.
        </p>
      </li>
      <li className="card">
        <h3>Lock</h3>
        <p>All picks lock when the event's first match starts, in either region.</p>
      </li>
      <li className="card">
        <h3>Points</h3>
        <p>
          On each map, a player gets {w.kill} per kill, {w.death} per death, {w.assist} per assist and {w.soul_rate} per
          100 souls per minute. Their score is the average of their maps, plus {w.advance_bonus} for each series that
          sends their team to the next stage. A player who does not play scores 0.
        </p>
      </li>
      <li className="card">
        <h3>Winning</h3>
        <p>The lineup with the most points wins the event. Tied lineups share the place.</p>
      </li>
      {season && (
        <li className="card">
          <h3>Season</h3>
          <p>Your best {season.best_events} events count towards the season.</p>
        </li>
      )}
    </ol>
  )
}
