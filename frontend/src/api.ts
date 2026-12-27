// Types and calls for the backend. backend/API.md describes every response.

export type Region = 'NA' | 'EU'

export interface User {
  id: number
  username: string
  avatar: string
  admin: boolean
}

export interface GameEvent {
  id: number
  season_id: number
  name: string
  locks_at: string
  locked: boolean
  finalized: boolean
  lineup_size: number
  max_per_team: number
  budget: number
}

export interface Weights {
  kill: number
  death: number
  assist: number
  soul_rate: number
  advance_bonus: number
}

export interface Series {
  id: number
  region: Region
  stage: 'qualifier' | 'challenger' | 'final'
  best_of: number
  team_a_id: number
  team_a: string
  team_b_id: number
  team_b: string
  starts_at: string
  winner_team_id: number | null
  maps: { id: number; number: number; winner_team_id: number | null }[]
}

export interface EventDetail extends GameEvent {
  weights: Weights
  series: Series[]
}

export interface Season {
  id: number
  name: string
  best_events: number
  weights: Weights
}

export interface MapScore {
  map_id: number
  kills: number
  deaths: number
  assists: number
  souls: number
  souls_per_minute: number
  soul_points: number
  points: number
}

export interface PlayerScore {
  maps: MapScore[]
  average: number
  bonus: number
  total: number
}

export interface EventPlayer {
  player_id: number
  name: string
  team_id: number
  team: string
  region: Region
  price: number
  score: PlayerScore | null
}

export interface PoolPlayer extends EventPlayer {
  form: number | null
  picks: number | null
}

export interface Lineup {
  event_id: number
  user_id: number
  locked: boolean
  cost: number
  points: number
  players: EventPlayer[]
}

export interface Standing {
  rank: number
  user_id: number
  username: string
  avatar: string
  points: number
  change: number | null
}

export interface Leaderboard {
  final: boolean
  standings: Standing[]
}

export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
  ) {
    super(message)
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response
  try {
    response = await fetch(path, init)
  } catch (error) {
    if (init?.signal?.aborted) throw error
    throw new ApiError('offline', 'Could not reach the server.')
  }
  if (response.status === 204) return undefined as T
  const body = await response.json().catch(() => null)
  if (!response.ok || body === null) {
    throw new ApiError(body?.error?.code ?? 'internal', body?.error?.message ?? 'Something went wrong.')
  }
  return body as T
}

export const get = <T>(path: string, signal?: AbortSignal) => request<T>(path, { signal })

export const saveLineup = (eventId: number, playerIds: number[]) =>
  request<Lineup>(`/api/events/${eventId}/my-lineup`, {
    method: 'PUT',
    body: JSON.stringify({ player_ids: playerIds }),
  })

export const logOut = () => request<void>('/auth/logout', { method: 'POST' })

export const devLogIn = (username: string) =>
  request<void>('/auth/dev', { method: 'POST', body: JSON.stringify({ username }) })
