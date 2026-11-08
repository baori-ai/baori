import { realDuration } from '../words.js'

export interface Pace {
  readonly real: boolean
  readonly speed: number
  readonly took?: number | undefined
}

const SPEEDS: Readonly<Record<number, string>> = { 0.5: 'half ', 2: 'double ' }

/** The pill's honest line: how fast the story plays, and how long the real run took. */
export const speedWords = ({ real, speed, took }: Pace): string => {
  const pace = SPEEDS[speed] ?? ''
  if (real) return pace === '' ? 'Played in real time' : `Played at ${pace}real time`
  return `Played at ${pace}story speed · the real run took ${realDuration(took)}`
}
