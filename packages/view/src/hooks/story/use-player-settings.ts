import { useCallback, useState } from 'react'

import {
  DEFAULT_SETTINGS,
  readSettings,
  SETTINGS_KEY,
  writeSettings,
  type PlayerSettings,
} from '../../state/story/player/settings.js'
import type { Speed } from '../../state/story/story-clock.js'
import type { Player } from './telling-types.js'

export interface Settings {
  readonly held: PlayerSettings
  readonly change: (patch: Partial<PlayerSettings>) => void
}

/** The player as the bar uses it: each choice of speed or Real time is also remembered. */
export interface PlayerModel extends Omit<Player, 'speed' | 'real'> {
  readonly settings: PlayerSettings
  readonly speed: (speed: Speed) => void
  readonly real: (on: boolean) => void
}

const remembered = (): PlayerSettings => {
  try {
    return readSettings(localStorage.getItem(SETTINGS_KEY))
  } catch {
    return DEFAULT_SETTINGS
  }
}

const remember = (settings: PlayerSettings): void => {
  try {
    localStorage.setItem(SETTINGS_KEY, writeSettings(settings))
  } catch {
    return
  }
}

/** Speed and Real time, remembered in this browser; a private window simply forgets them. */
export function usePlayerSettings(): Settings {
  const [held, setHeld] = useState(remembered)
  const change = useCallback((patch: Partial<PlayerSettings>) => {
    setHeld((was) => {
      const next = { ...was, ...patch }
      remember(next)
      return next
    })
  }, [])
  return { held, change }
}

export const playerModel = (
  player: Player | undefined,
  settings: Settings,
): PlayerModel | undefined =>
  player === undefined
    ? undefined
    : {
        ...player,
        settings: settings.held,
        speed: (speed) => {
          player.speed(speed)
          settings.change({ speed })
        },
        real: (on) => {
          player.real(on)
          settings.change({ real: on })
        },
      }
