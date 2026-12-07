import { localOf, LOOKS, trot } from './looks.js'

/**
 * Bao's gestures that mean something: each is fixed by what happens at the step, never drawn at random, so a
 * person learns them once. A wait naps, a person deciding is watched, a step not needed is trotted past, an AI
 * step closes the logo's brackets, the end of a run that finished is the one big celebration, and two steps at
 * once are both watched. Anything else is a plain rest.
 */
export type Gesture = 'nap' | 'watch' | 'glance' | 'think' | 'celebrate' | 'both' | 'rest'

/** How Bao's eyes look: open, asleep, glad, wide awake, or spinning while an AI step thinks. */
export type BaoEyes = 'open' | 'nap' | 'happy' | 'wide' | 'spin'

/** Bao's gesture durations in milliseconds, read from the --duration-bao-* tokens. */
export interface BaoTokens {
  readonly trot: number
  readonly settle: number
  readonly stretch: number
  readonly hop: number
  readonly wag: number
  readonly eyes: number
  readonly z: number
}

export interface GestureBeat {
  readonly kind: string
  /** The kind of the step the beat is at, when it is at one. */
  readonly step?: string | undefined
  readonly completed: boolean
}

export interface GestureMoment {
  readonly gesture: Gesture
  /** Story time since the beat began, in milliseconds. */
  readonly since: number
  readonly travel: number
  readonly duration: number
  readonly reduced: boolean
  readonly tokens: BaoTokens
}

/** Bao's look at one moment: every number a transform or an opacity, so a frame paints without React. */
export interface BaoLook {
  readonly eyes: BaoEyes
  /** How far Bao is off the ground, in his own units. */
  readonly lift: number
  /** A whole turn of the body, in degrees. */
  readonly spin: number
  /** A lean or a wag, in degrees. */
  readonly tilt: number
  readonly squashX: number
  readonly squashY: number
  /** Where the eyes look, in his own units. */
  readonly lookX: number
  readonly lookY: number
  /** The spinning eyes' angle, in radians. */
  readonly orbit: number
  /** How closed the logo's brackets are around him: 0 open and gone, 1 closed in. */
  readonly brackets: number
  /** The nap's z: how much shows and how far it has floated up. */
  readonly z: number
  readonly zRise: number
}

/** The fixed gesture for what happens at a beat: the same kind always gets the same gesture. */
export const gestureOf = ({ kind, step, completed }: GestureBeat): Gesture => {
  if (kind === 'wait') return 'nap'
  if (kind === 'decision') return 'watch'
  if (kind === 'skipped') return 'glance'
  if (kind === 'parallel') return 'both'
  if (kind === 'finish') return completed ? 'celebrate' : 'rest'
  return step === 'ai' ? 'think' : 'rest'
}

/**
 * Bao's look at a moment of a beat: a pure function of story time, so pause, seek and speed are free. While he
 * travels he trots; under reduced motion he does not move at all and holds the gesture's still pose.
 */
export const gestureAt = (moment: GestureMoment): BaoLook => {
  const look = LOOKS[moment.gesture](localOf(moment))
  return moment.reduced ? look : { ...look, lift: look.lift + trot(moment) }
}
