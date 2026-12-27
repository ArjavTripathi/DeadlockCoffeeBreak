import { useEffect, useState, type ReactNode } from 'react'
import type { EventPlayer, GameEvent } from './api'
import { formatRemaining } from './events'
import type { Load } from './useLoad'

/** Shows a request's loading and error states, then its data. */
export function Loaded<T>({ load, children }: { load: Load<T>; children: (data: T) => ReactNode }) {
  if (load.data !== null) return children(load.data)
  if (load.error) {
    return (
      <div className="message" data-state="error" role="alert">
        <p>{load.error.message}</p>
        <button onClick={load.reload}>Try again</button>
      </div>
    )
  }
  return (
    <p className="message" data-state="loading" role="status">
      Loading
    </p>
  )
}

export function LogInLink() {
  return (
    <a className="log-in" href="/auth/discord/login">
      Log in with Discord
    </a>
  )
}

const ALMOST_LOCKED_MS = 10 * 60_000

/** Counts down to the lock and calls onLock once when it gets there. */
export function LockCountdown({ event, onLock }: { event: GameEvent; onLock: () => void }) {
  const [now, setNow] = useState(Date.now)
  const locksAt = Date.parse(event.locks_at)
  const passed = now >= locksAt

  useEffect(() => {
    if (event.locked) return
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [event.locked])

  // The server decides when an event is locked, so ask it again.
  useEffect(() => {
    if (passed && !event.locked) onLock()
  }, [passed, event.locked, onLock])

  if (event.locked) {
    return (
      <p className="countdown" data-state="locked">
        Picks are locked
      </p>
    )
  }
  return (
    <p className="countdown" data-state={locksAt - now <= ALMOST_LOCKED_MS ? 'almost' : 'open'}>
      Picks lock in <time dateTime={event.locks_at}>{formatRemaining(locksAt - now)}</time>
    </p>
  )
}

export function EventSelect({ events, value, onChange }: {
  events: GameEvent[]
  value: number
  onChange: (id: number) => void
}) {
  return (
    <label className="event-select">
      Event{' '}
      <select value={value} onChange={(e) => onChange(Number(e.target.value))}>
        {events.map((e) => (
          <option key={e.id} value={e.id}>
            {e.name}
          </option>
        ))}
      </select>
    </label>
  )
}

/** One row per map, then how those maps became the player's total. */
export function PointsBreakdown({ players }: { players: EventPlayer[] }) {
  return players.map((p) => (
    <section key={p.player_id} className="breakdown">
      <h3>
        {p.name} ({p.team})
      </h3>
      {p.score ? (
        <table>
          <thead>
            <tr>
              <th>Map</th>
              <th>Kills</th>
              <th>Deaths</th>
              <th>Assists</th>
              <th>Souls per minute</th>
              <th>Points</th>
            </tr>
          </thead>
          <tbody>
            {p.score.maps.map((m, i) => (
              <tr key={m.map_id}>
                <td>{i + 1}</td>
                <td>{m.kills}</td>
                <td>{m.deaths}</td>
                <td>{m.assists}</td>
                <td>{Math.round(m.souls_per_minute)}</td>
                <td>{m.points.toFixed(2)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <td colSpan={6}>
                Average {p.score.average.toFixed(2)}, advance bonus {p.score.bonus}, total{' '}
                <strong>{p.score.total.toFixed(2)}</strong>
              </td>
            </tr>
          </tfoot>
        </table>
      ) : (
        <p>No maps played yet</p>
      )}
    </section>
  ))
}
