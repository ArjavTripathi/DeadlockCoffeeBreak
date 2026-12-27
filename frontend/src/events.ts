import type { GameEvent, Series } from './api'

/** The next event to pick for, or the latest one if none is open. */
export function currentEvent(events: GameEvent[]): GameEvent | undefined {
  // The backend sorts events newest first, so the last open one is the soonest.
  return events.findLast((e) => !e.locked) ?? events[0]
}

/** The latest event that has started, or the next one if none has. */
export function latestStarted(events: GameEvent[]): GameEvent | undefined {
  return events.find((e) => e.locked) ?? events.at(-1)
}

export type SeriesState = 'upcoming' | 'live' | 'finished'

export function seriesState(series: Series, now: number): SeriesState {
  if (series.winner_team_id !== null) return 'finished'
  return Date.parse(series.starts_at) <= now ? 'live' : 'upcoming'
}

export function mapsWon(series: Series, teamId: number): number {
  return series.maps.filter((m) => m.winner_team_id === teamId).length
}

export function formatRemaining(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000))
  const days = Math.floor(total / 86400)
  const two = (n: number) => String(n).padStart(2, '0')
  const hours = two(Math.floor(total / 3600) % 24)
  const minutes = two(Math.floor(total / 60) % 60)
  return days > 0 ? `${days}d ${hours}h ${minutes}m` : `${hours}h ${minutes}m ${two(total % 60)}s`
}

export const formatTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })
