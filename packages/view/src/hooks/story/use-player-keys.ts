import { useEffect, useEffectEvent } from 'react'

import { THEME_CHOICES } from '../../state/look/look.js'
import { decisionAt } from '../../state/story/player/segments.js'
import { prefs } from '../shell/prefs-here.js'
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

/** Where a single key may act: the stage and its cards, the player bar, or no control focused at all. */
const STORY_PLACES = '.stage-wrap, .player'

/** The Play buttons N may press: only one that shows now and is not disabled. */
const PLAY_KEY = '[data-play-key="yes"]'

const visiblePlay = (): HTMLButtonElement | undefined =>
  [...document.querySelectorAll<HTMLButtonElement>(PLAY_KEY)].find(
    (button) => !button.disabled && button.getClientRects().length > 0,
  )

const pressPlay = (): boolean => {
  const play = visiblePlay()
  play?.click()
  return play !== undefined
}

const nextTheme = (): boolean => {
  const at = THEME_CHOICES.indexOf(prefs.theme.get())
  const next = THEME_CHOICES[(at + 1) % THEME_CHOICES.length] ?? 'system'
  prefs.theme.set(next)
  return true
}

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
  n: pressPlay,
  t: nextTheme,
}

const within = (target: EventTarget | null, selector: string): boolean =>
  target instanceof Element && target.closest(selector) !== null

const onStory = (target: EventTarget | null): boolean =>
  target === null ||
  target === document.body ||
  target === document.documentElement ||
  within(target, STORY_PLACES)

const free = (event: KeyboardEvent): boolean =>
  onStory(event.target) &&
  !event.ctrlKey &&
  !event.metaKey &&
  !event.altKey &&
  !within(event.target, FIELDS) &&
  (!within(event.target, 'button') || within(event.target, PLAYER_BUTTONS))

const actOf = (event: KeyboardEvent): Act | undefined =>
  ACTS[event.key.length === 1 ? event.key.toLowerCase() : event.key]

/**
 * The player's keys while a story is told: arrows, D, Home, F for presenter mode, T for the next theme and N for the
 * Play button that shows. A single key acts only from the stage or the player bar, never while typing in a field.
 */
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
