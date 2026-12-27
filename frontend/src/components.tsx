import { useEffect, useState, type ReactNode } from 'react'
import type { EventPlayer, GameEvent, PlayerScore } from './api'
import { formatRemaining } from './events'
import type { Load } from './useLoad'

export function Message({ title, tone, children }: {
  title: string
  tone?: 'error'
  children?: ReactNode
}) {
  return (
    <div className="card message" data-tone={tone} role={tone === 'error' ? 'alert' : 'status'}>
      <h3>{title}</h3>
      {children}
    </div>
  )
}

/** Shows a request's loading and error states, then its data. */
export function Loaded<T>({ load, name, children }: {
  load: Load<T>
  name: string
  children: (data: T) => ReactNode
}) {
  if (load.data !== null) return children(load.data)
  if (load.error) {
    return (
      <Message title={`${name} did not load`} tone="error">
        <p>{load.error.message}</p>
        <button className="button secondary" onClick={load.reload}>
          Try again
        </button>
      </Message>
    )
  }
  return (
    <Message title={`Loading ${name.toLowerCase()}…`}>
      <div className="skeleton" aria-hidden />
    </Message>
  )
}

export function LogInLink() {
  return (
    <a className="button primary" href="/auth/discord/login">
      Log in with Discord
    </a>
  )
}

/** The first two letters of a name, standing in for a picture. */
export function Initials({ name }: { name: string }) {
  return (
    <span className="initials" aria-hidden>
      {name.replace(/^team /i, '').slice(0, 2).toUpperCase()}
    </span>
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

  const remaining = locksAt - now
  const almost = !event.locked && remaining <= ALMOST_LOCKED_MS
  let label = almost ? 'Almost locked · save now' : 'Picks lock in'
  let value = formatRemaining(remaining)
  if (event.locked) {
    label = 'Picks are locked'
    value = event.finalized ? 'Event over' : 'Event live'
  }
  return (
    <div className="card countdown" data-state={event.locked ? 'locked' : almost ? 'almost' : 'open'}>
      <span className="label">{label}</span>
      <strong>{value}</strong>
      <span>Lock: first match of the event</span>
    </div>
  )
}

export function EventSelect({ events, value, onChange }: {
  events: GameEvent[]
  value: number
  onChange: (id: number) => void
}) {
  return (
    <label className="field">
      Event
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

/** Average stats per map, so that each row adds up to the player's total. */
export function PointsBreakdown({ players }: { players: EventPlayer[] }) {
  return (
    <div className="table-scroll">
      <table className="rows breakdown">
        <thead>
          <tr>
            <th>Player</th>
            <th>K</th>
            <th>D</th>
            <th>A</th>
            <th>Souls pts</th>
            <th>Advance</th>
            <th>Total</th>
          </tr>
        </thead>
        <tbody>
          {players.map((p) => (
            <tr key={p.player_id}>
              <td>
                <div className="who">
                  <Initials name={p.name} />
                  <div>
                    <strong>{p.name}</strong>
                    <span>{p.team}</span>
                  </div>
                </div>
              </td>
              {p.score ? <ScoreCells score={p.score} /> : <td colSpan={6}>No maps played yet</td>}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ScoreCells({ score }: { score: PlayerScore }) {
  const average = (stat: 'kills' | 'deaths' | 'assists' | 'soul_points') =>
    score.maps.reduce((sum, m) => sum + m[stat], 0) / score.maps.length
  // One decimal, but only when it says something: 9, 9.5.
  const short = (n: number) => String(Math.round(n * 10) / 10)
  return (
    <>
      <td>{short(average('kills'))}</td>
      <td>{short(average('deaths'))}</td>
      <td>{short(average('assists'))}</td>
      <td>+{average('soul_points').toFixed(1)}</td>
      <td>{score.bonus > 0 ? `+${score.bonus}` : score.bonus}</td>
      <td>{score.total.toFixed(1)}</td>
    </>
  )
}
