import { useEffect, useEffectEvent } from 'react'

import { decisionAt } from '../../state/story/player/segments.js'
import { viewAway } from '../shell/view-away.js'
import type { Reel } from './telling-types.js'
import type { PlayerModel } from './use-player-settings.js'

export interface PlayerKeys {
  readonly reel: Reel
  /** A replay's controls; a live story has none, so only presenter mode answers. */
  readonly player: PlayerModel | undefined
  readonly presenter: () => void
}

type Act = (keys: PlayerKeys) => boolean

const FIELDS = 'input, textarea, select, a, summary, [contenteditable]'

/** Buttons whose keys the player may take: its own, and a run row, as Space does. */
const PLAYER_BUTTONS = '.player, [data-run]'

const moved = (keys: PlayerKeys, move: (player: PlayerModel) => void): boolean => {
  if (keys.player === undefined) return false
  move(keys.player)
  return true
}

const ACTS: Readonly<Record<string, Act>> = {
  ArrowLeft: (keys) =>
    moved(keys, (player) => {
      player.step(-1)
    }),
  ArrowRight: (keys) =>
    moved(keys, (player) => {
      player.step(1)
    }),
  Home: (keys) =>
    moved(keys, (player) => {
      player.to(0)
    }),
  d: (keys) => {
    const at = decisionAt(keys.reel.beats)
    return (
      at >= 0 &&
      moved(keys, (player) => {
        player.to(at)
      })
    )
  },
  f: (keys) => {
    keys.presenter()
    return true
  },
}

const within = (target: EventTarget | null, selector: string): boolean =>
  target instanceof Element && target.closest(selector) !== null

const free = (event: KeyboardEvent): boolean =>
  !event.ctrlKey &&
  !event.metaKey &&
  !event.altKey &&
  !within(event.target, FIELDS) &&
  (!within(event.target, 'button') || within(event.target, PLAYER_BUTTONS))

const actOf = (event: KeyboardEvent): Act | undefined =>
  ACTS[event.key.length === 1 ? event.key.toLowerCase() : event.key]

/** The player's keys while a story is told: arrows, D, Home, and F for presenter mode. */
export function usePlayerKeys(keys: PlayerKeys | undefined): void {
  const answer = useEffectEvent((event: KeyboardEvent): void => {
    const act = actOf(event)
    if (keys === undefined || act === undefined || !free(event) || viewAway()) return
    if (event.repeat && event.key.length === 1) return
    if (act(keys)) event.preventDefault()
  })
  useEffect(() => {
    const onKey = (event: KeyboardEvent): void => {
      answer(event)
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
    }
  }, [])
}
