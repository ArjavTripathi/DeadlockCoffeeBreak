import { useState } from 'react'
import { ApiError, saveLineup, type GameEvent, type Lineup, type PoolPlayer } from '../api'
import { Loaded, LockCountdown, LogInLink } from '../components'
import { currentEvent } from '../events'
import { blockFor, budgetLeft, type Block } from '../lineup'
import { useSession } from '../session'
import { useLoad, type Load } from '../useLoad'

export function TeamBuilder() {
  const session = useSession()
  const events = useLoad<GameEvent[]>('/api/events')
  const event = currentEvent(events.data ?? [])
  const pool = useLoad<PoolPlayer[]>(event ? `/api/events/${event.id}/players` : null)
  const saved = useLoad<Lineup>(event && session.data ? `/api/events/${event.id}/my-lineup` : null)

  // Wait for the saved lineup, so the builder can start from it. Having none
  // yet, or being logged out, is fine.
  const loggedOut = session.error?.code === 'login_required'
  const ready = loggedOut || saved.data !== null || saved.error?.code === 'not_found'
  const waitingFor: Load<unknown> = session.data ? saved : session

  return (
    <>
      <h1>Team builder</h1>
      <Loaded load={events}>
        {() =>
          event ? (
            <>
              <h2>{event.name}</h2>
              <LockCountdown event={event} onLock={events.reload} />
              <Loaded load={pool}>
                {(players) =>
                  ready ? (
                    <Builder
                      key={event.id}
                      event={event}
                      pool={players}
                      saved={saved.data?.players.map((p) => p.player_id) ?? []}
                      loggedIn={!loggedOut}
                    />
                  ) : (
                    <Loaded load={waitingFor}>{() => null}</Loaded>
                  )
                }
              </Loaded>
            </>
          ) : (
            <p>No events yet</p>
          )
        }
      </Loaded>
    </>
  )
}

type SaveState = 'idle' | 'saving' | 'saved' | ApiError

function Builder({ event, pool, saved, loggedIn }: {
  event: GameEvent
  pool: PoolPlayer[]
  saved: number[]
  loggedIn: boolean
}) {
  const [ids, setIds] = useDraft(event, saved)
  const [save, setSave] = useState<SaveState>(saved.length > 0 ? 'saved' : 'idle')
  const picks = ids.flatMap((id) => pool.find((p) => p.player_id === id) ?? [])

  function change(next: number[]) {
    setIds(next)
    setSave('idle')
  }

  async function submit() {
    setSave('saving')
    try {
      await saveLineup(event.id, picks.map((p) => p.player_id))
      setSave('saved')
    } catch (error) {
      setSave(error as ApiError)
    }
  }

  return (
    <>
      <LineupPanel
        event={event}
        picks={picks}
        save={save}
        loggedIn={loggedIn}
        onRemove={(id) => change(ids.filter((other) => other !== id))}
        onSave={submit}
      />
      <PlayerList
        event={event}
        pool={pool}
        picks={picks}
        onAdd={(id) => change([...picks.map((p) => p.player_id), id])}
        onRemove={(id) => change(ids.filter((other) => other !== id))}
      />
    </>
  )
}

/**
 * Keeps unsaved picks for this browser tab, because logging in with Discord
 * leaves the site and comes back.
 */
function useDraft(event: GameEvent, saved: number[]) {
  const key = `lineup-${event.id}`
  const [ids, setIds] = useState<number[]>(() => {
    const draft = event.locked ? null : sessionStorage.getItem(key)
    return draft ? JSON.parse(draft) : saved
  })
  function update(next: number[]) {
    sessionStorage.setItem(key, JSON.stringify(next))
    setIds(next)
  }
  return [ids, update] as const
}

function LineupPanel({ event, picks, save, loggedIn, onRemove, onSave }: {
  event: GameEvent
  picks: PoolPlayer[]
  save: SaveState
  loggedIn: boolean
  onRemove: (id: number) => void
  onSave: () => void
}) {
  const missing = event.lineup_size - picks.length
  return (
    <section className="lineup">
      <h2>Your lineup</h2>
      <p>
        ${budgetLeft(event, picks)} of ${event.budget} left
      </p>
      <ol>
        {picks.map((p) => (
          <li key={p.player_id} data-state="filled">
            {p.name}, {p.team}, ${p.price}{' '}
            {!event.locked && (
              <button aria-label={`Remove ${p.name}`} onClick={() => onRemove(p.player_id)}>
                Remove
              </button>
            )}
          </li>
        ))}
        {Array.from({ length: missing }, (_, i) => (
          <li key={`empty-${i}`} data-state="empty">
            Empty
          </li>
        ))}
      </ol>
      {save instanceof ApiError && <p role="alert">Not saved. {save.message}</p>}
      {save === 'saved' && <p role="status">Lineup saved</p>}
      {!event.locked &&
        (loggedIn ? (
          <button disabled={missing > 0 || save === 'saving' || save === 'saved'} onClick={onSave}>
            {missing > 0 ? `Pick ${missing} more to save` : 'Save lineup'}
          </button>
        ) : (
          <LogInLink />
        ))}
    </section>
  )
}

const blockLabels: Record<Block, string> = {
  locked: 'Locked',
  full: 'Lineup full',
  team_limit: 'Team limit reached',
  over_budget: 'Over budget',
}

const sorts = {
  price: (p: PoolPlayer) => p.price,
  points: (p: PoolPlayer) => p.form ?? -Infinity,
}

function PlayerList({ event, pool, picks, onAdd, onRemove }: {
  event: GameEvent
  pool: PoolPlayer[]
  picks: PoolPlayer[]
  onAdd: (id: number) => void
  onRemove: (id: number) => void
}) {
  const [search, setSearch] = useState('')
  const [team, setTeam] = useState('')
  const [region, setRegion] = useState('')
  const [sort, setSort] = useState<keyof typeof sorts>('price')
  const teams = [...new Set(pool.map((p) => p.team))].sort()
  const shown = pool
    .filter(
      (p) =>
        p.name.toLowerCase().includes(search.trim().toLowerCase()) &&
        (!team || p.team === team) &&
        (!region || p.region === region),
    )
    .sort((a, b) => sorts[sort](b) - sorts[sort](a) || a.name.localeCompare(b.name))

  return (
    <section className="players">
      <h2>Players</h2>
      <div className="filters">
        <label>
          Search <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} />
        </label>{' '}
        <label>
          Team{' '}
          <select value={team} onChange={(e) => setTeam(e.target.value)}>
            <option value="">All teams</option>
            {teams.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
        </label>{' '}
        <label>
          Region{' '}
          <select value={region} onChange={(e) => setRegion(e.target.value)}>
            <option value="">All regions</option>
            <option>NA</option>
            <option>EU</option>
          </select>
        </label>{' '}
        <label>
          Sort by{' '}
          <select value={sort} onChange={(e) => setSort(e.target.value as keyof typeof sorts)}>
            <option value="price">Price</option>
            <option value="points">Points per map</option>
          </select>
        </label>
      </div>
      {shown.length === 0 && <p>No players match</p>}
      <ul>
        {shown.map((p) => {
          const selected = picks.includes(p)
          const block = selected ? null : blockFor(event, picks, p)
          const state = event.locked ? 'locked' : selected ? 'selected' : block ? 'unavailable' : 'default'
          return (
            <li key={p.player_id} className="player" data-state={state}>
              {p.name}, {p.team}, {p.region}, ${p.price}, {p.form === null ? 'no points yet' : `${p.form} points per map`}{' '}
              <button
                aria-label={`${selected ? 'Remove' : 'Add'} ${p.name}`}
                disabled={event.locked || block !== null}
                onClick={() => (selected ? onRemove(p.player_id) : onAdd(p.player_id))}
              >
                {event.locked ? blockLabels.locked : selected ? 'Remove' : block ? blockLabels[block] : 'Add'}
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
