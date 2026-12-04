import type { Dispatch } from 'react'
import type { Plan } from '@baori/contract'

import type { Clock } from '../../data/clock.js'
import { motionIsReduced } from '../../state/look/look.js'
import type { Spot } from '../../diagram/journey/spot.js'
import type { ViewAction } from '../../state/reduce-view.js'
import type { Frame } from '../../state/story/frame/frames.js'
import type { PlayerSettings } from '../../state/story/player/settings.js'
import type { Speed } from '../../state/story/story-clock.js'
import type { Receipt } from '../../state/story/receipt/receipt.js'
import type { StoryBeat } from '../../state/story/story.js'

/** What a story shows now: the current beat's caption and the step the camera frames. */
export interface Shown {
  readonly caption: string
  readonly spot?: Spot
  /** A replay paused on its title, waiting for Play the story. */
  readonly waiting?: boolean
  readonly playing?: boolean
  readonly speed?: number
  /** The current beat's place in the story. */
  readonly index?: number
}

/** A replay's controls: every move lands on the story clock, and Real time retells the story. */
export interface Player {
  readonly toggle: () => boolean
  readonly seek: (t: number) => void
  readonly step: (by: number) => void
  readonly to: (index: number) => void
  readonly speed: (speed: Speed) => void
  readonly real: (on: boolean) => void
}

/** The story as a moving picture reads it: its timed beats and the story clock's t now. */
export interface Reel {
  readonly beats: readonly StoryBeat[]
  readonly now: () => number
  readonly completed: boolean
  readonly reduced: boolean
  readonly real: boolean
  readonly receipt: Receipt
  readonly ticket: string
  readonly frame: Frame
  readonly took?: number
  /** The run the story tells: it seeds Bao's personality, so a replay and a saved story file draw the same. */
  readonly runId: string
}

export interface Telling {
  readonly runId: string
  readonly clock: Clock
  readonly dispatch: Dispatch<ViewAction>
  readonly plan: () => Plan | undefined
  readonly refresh: () => void
  readonly onShown: (shown: Shown) => void
  readonly onToggle: (toggle: () => boolean) => void
  readonly onReel: (reel: Reel | undefined) => void
  readonly onPlayer: (player: Player | undefined) => void
  readonly settings: () => PlayerSettings
}

export const NOTHING: Shown = { caption: '' }

export const untaken = (): boolean => false

export const urlOf = (runId: string): string => `/api/runs/${encodeURIComponent(runId)}/events`

/** Whether motion is reduced: the root attribute Settings and the pre-paint script set, the one source of truth. */
export const reducedMotion = (): boolean =>
  motionIsReduced(typeof document === 'undefined' ? undefined : document.documentElement)
