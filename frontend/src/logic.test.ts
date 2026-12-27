import { expect, test } from 'vitest'
import type { EventPlayer, GameEvent, Series } from './api'
import { currentEvent, formatRemaining, latestStarted, mapsWon, seriesState } from './events'
import { blockFor, budgetLeft } from './lineup'

const rules = { locked: false, lineup_size: 3, max_per_team: 2, budget: 60 }
const player = (player_id: number, team_id: number, price: number) =>
  ({ player_id, team_id, price }) as EventPlayer

test('blockFor names the rule that stops a pick', () => {
  const picks = [player(1, 1, 20), player(2, 1, 20)]
  expect(budgetLeft(rules, picks)).toBe(20)
  expect(blockFor(rules, picks, player(3, 2, 20))).toBeNull()
  expect(blockFor(rules, picks, player(3, 2, 21))).toBe('over_budget')
  expect(blockFor(rules, picks, player(3, 1, 5))).toBe('team_limit')
  expect(blockFor(rules, [...picks, player(3, 2, 5)], player(4, 3, 1))).toBe('full')
  expect(blockFor({ ...rules, locked: true }, [], player(1, 1, 1))).toBe('locked')
})

test('picks the right event to show', () => {
  const event = (id: number, locked: boolean) => ({ id, locked }) as GameEvent
  const events = [event(4, false), event(3, false), event(2, true), event(1, true)]
  expect(currentEvent(events)?.id).toBe(3)
  expect(latestStarted(events)?.id).toBe(2)
  expect(currentEvent([event(1, true)])?.id).toBe(1)
  expect(currentEvent([])).toBeUndefined()
})

test('series state and score', () => {
  const series = {
    starts_at: '2026-12-10T02:00:00Z',
    winner_team_id: null,
    maps: [{ winner_team_id: 1 }, { winner_team_id: 1 }, { winner_team_id: null }],
  } as Series
  const start = Date.parse(series.starts_at)
  expect(seriesState(series, start - 1)).toBe('upcoming')
  expect(seriesState(series, start)).toBe('live')
  expect(seriesState({ ...series, winner_team_id: 1 }, start)).toBe('finished')
  expect(mapsWon(series, 1)).toBe(2)
  expect(mapsWon(series, 2)).toBe(0)
})

test('formatRemaining', () => {
  expect(formatRemaining(((2 * 24 + 4) * 60 + 17) * 60_000)).toBe('2d 04h 17m')
  expect(formatRemaining(299_000)).toBe('00h 04m 59s')
  expect(formatRemaining(-5)).toBe('00h 00m 00s')
})
