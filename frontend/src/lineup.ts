import type { EventPlayer, GameEvent } from './api'

// The backend checks these rules again when a lineup is saved. Here they only
// decide which players can be added.

export type Block = 'locked' | 'full' | 'team_limit' | 'over_budget'

type Rules = Pick<GameEvent, 'locked' | 'lineup_size' | 'max_per_team' | 'budget'>

export function budgetLeft(rules: Rules, picks: EventPlayer[]): number {
  return rules.budget - picks.reduce((sum, p) => sum + p.price, 0)
}

/** Says why a player cannot be added, or returns null if they can. */
export function blockFor(rules: Rules, picks: EventPlayer[], player: EventPlayer): Block | null {
  if (rules.locked) return 'locked'
  if (picks.length >= rules.lineup_size) return 'full'
  if (picks.filter((p) => p.team_id === player.team_id).length >= rules.max_per_team) return 'team_limit'
  if (player.price > budgetLeft(rules, picks)) return 'over_budget'
  return null
}
