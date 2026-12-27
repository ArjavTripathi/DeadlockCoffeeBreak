import { useState } from 'react'
import { ApiError, saveLineup, type GameEvent, type Lineup, type PoolPlayer } from '../api'
import { Initials, Loaded, LockCountdown, LogInLink, Message } from '../components'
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
      <Loaded load={events} name="Events">
        {() =>
          event ? (
            <>
              <h2>{event.name}</h2>
              <LockCountdown event={event} onLock={events.reload} />
              <Loaded load={pool} name="Players">
                {(players) =>
                  ready ? (
                    <Builder
                      key={event.id}
                      event={event}
                      pool={players}
                      saved={saved.data?.players.map((p) => p.player_id) ?? []}
                      loggedIn={!loggedOut}
                      onSaved={saved.reload}
                    />
                  ) : (
                    <Loaded load={waitingFor} name="Your lineup">{() => null}</Loaded>
                  )
                }
              </Loaded>
            </>
          ) : (
            <Message title="No events yet" />
          )
        }
      </Loaded>
    </>
  )
}

type SaveState = 'idle' | 'saving' | 'saved' | ApiError

function Builder({ event, pool, saved, loggedIn, onSaved }: {
  event: GameEvent
  pool: PoolPlayer[]
  saved: number[]
  loggedIn: boolean
  onSaved: () => void
}) {
  const [ids, setIds, clearDraft] = useDraft(event, saved)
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
      clearDraft()
      onSaved()
      setSave('saved')
    } catch (error) {
      setSave(error as ApiError)
    }
  }

  return (
    <div className="builder">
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
    </div>
  )
}

/**
 * Keeps unsaved picks for this browser tab, because logging in with Discord
 * leaves the site and comes back. Once the event locks, only what was saved
 * counts, so that is what it returns.
 */
function useDraft(event: GameEvent, saved: number[]) {
  const key = `lineup-${event.id}`
  const [ids, setIds] = useState<number[]>(() => {
    const draft = sessionStorage.getItem(key)
    return draft ? JSON.parse(draft) : saved
  })
  function update(next: number[]) {
    sessionStorage.setItem(key, JSON.stringify(next))
    setIds(next)
  }
  const clear = () => sessionStorage.removeItem(key)
  return [event.locked ? saved : ids, update, clear] as const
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
    <section className="card lineup">
      <div className="lineup-top">
        <h2>Your lineup</h2>
        <span className="price">
          ${budgetLeft(event, picks)} of ${event.budget} left
        </span>
      </div>
      <ol>
        {picks.map((p) => (
          <li key={p.player_id} className="slot">
            <div className="who">
              <Initials name={p.name} />
              <div>
                <strong>{p.name}</strong>
                <span>{p.team}</span>
              </div>
            </div>
            <span className="price">${p.price}</span>
            {!event.locked && (
              <button className="button ghost" aria-label={`Remove ${p.name}`} onClick={() => onRemove(p.player_id)}>
                ×
              </button>
            )}
          </li>
        ))}
        {Array.from({ length: missing }, (_, i) => (
          <li key={`empty-${i}`} className="slot empty">
            Slot {picks.length + i + 1} · Pick a player
          </li>
        ))}
      </ol>
      {save instanceof ApiError && (
        <p className="error" role="alert">
          {save.code === 'offline' ? 'Could not save. Check your connection and try again.' : `Could not save: ${save.message}.`}
        </p>
      )}
      <SaveButton event={event} missing={missing} save={save} loggedIn={loggedIn} onSave={onSave} />
    </section>
  )
}

function SaveButton({ event, missing, save, loggedIn, onSave }: {
  event: GameEvent
  missing: number
  save: SaveState
  loggedIn: boolean
  onSave: () => void
}) {
  if (event.locked) return <button className="button" disabled>Locked</button>
  if (missing > 0) return <button className="button" disabled>Pick {missing} more to save</button>
  if (!loggedIn) return <LogInLink />
  if (save === 'saved') {
    return (
      <p className="button saved" role="status">
        ✓ Lineup saved
      </p>
    )
  }
  return (
    <button className="button primary" disabled={save === 'saving'} onClick={onSave}>
      {save instanceof ApiError ? 'Retry save' : save === 'saving' ? 'Saving…' : 'Save lineup'}
    </button>
  )
}

const blockLabels: Record<Block, string> = {
  locked: 'Locked',
  full: 'Lineup full',
  team_limit: 'Team limit',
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
    <section className="stack">
      <div className="grid filters">
        <label className="field">
          Search
          <input type="search" placeholder="Player name" value={search} onChange={(e) => setSearch(e.target.value)} />
        </label>
        <label className="field">
          Team
          <select value={team} onChange={(e) => setTeam(e.target.value)}>
            <option value="">All teams</option>
            {teams.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
        </label>
        <label className="field">
          Region
          <select value={region} onChange={(e) => setRegion(e.target.value)}>
            <option value="">All regions</option>
            <option>NA</option>
            <option>EU</option>
          </select>
        </label>
        <label className="field">
          Sort by
          <select value={sort} onChange={(e) => setSort(e.target.value as keyof typeof sorts)}>
            <option value="price">Price: high to low</option>
            <option value="points">Points: high to low</option>
          </select>
        </label>
      </div>
      {shown.length === 0 && <Message title="No players match" />}
      <div className="grid">
        {shown.map((p) => {
          const selected = picks.includes(p)
          return (
            <PlayerCard
              key={p.player_id}
              player={p}
              selected={selected}
              block={event.locked ? 'locked' : selected ? null : blockFor(event, picks, p)}
              onClick={() => (selected ? onRemove(p.player_id) : onAdd(p.player_id))}
            />
          )
        })}
      </div>
    </section>
  )
}

function PlayerCard({ player, selected, block, onClick }: {
  player: PoolPlayer
  selected: boolean
  block: Block | null
  onClick: () => void
}) {
  return (
    <article className="card player" data-state={block ? 'blocked' : selected ? 'selected' : 'open'}>
      <div className="player-top">
        <h3>{player.name}</h3>
        <span>{player.region}</span>
        <span className="price-tag">${player.price}</span>
      </div>
      <p>
        {player.team}
        <br />
        <strong>{player.form?.toFixed(1) ?? '–'}</strong> pts / map
      </p>
      <button
        className={selected && !block ? 'button primary' : 'button'}
        aria-label={`${selected ? 'Remove' : 'Add'} ${player.name}`}
        disabled={block !== null}
        onClick={onClick}
      >
        {block ? blockLabels[block] : selected ? 'Selected · Remove' : 'Add'}
      </button>
    </article>
  )
}
