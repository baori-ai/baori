import type { Speed } from '../story-clock.js'

export interface PlayerSettings {
  readonly speed: Speed
  readonly real: boolean
}

export const SETTINGS_KEY = 'baori.view.player'

export const DEFAULT_SETTINGS: PlayerSettings = { speed: 1, real: false }

const SPEEDS: readonly number[] = [0.5, 1, 2]

const parsed = (raw: string): unknown => {
  try {
    return JSON.parse(raw)
  } catch {
    return undefined
  }
}

const isSpeed = (value: unknown): value is Speed => SPEEDS.includes(value as number)

/** The remembered speed and Real time; anything missing or out of range falls back. */
export const readSettings = (raw: string | null): PlayerSettings => {
  const held = raw === null ? undefined : parsed(raw)
  if (typeof held !== 'object' || held === null) return DEFAULT_SETTINGS
  const { speed, real } = held as { readonly speed?: unknown; readonly real?: unknown }
  return {
    speed: isSpeed(speed) ? speed : DEFAULT_SETTINGS.speed,
    real: real === true,
  }
}

export const writeSettings = (settings: PlayerSettings): string =>
  JSON.stringify({ speed: settings.speed, real: settings.real })
