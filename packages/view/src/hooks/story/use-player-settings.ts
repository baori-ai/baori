import { useCallback } from 'react'

import type { PlayerSettings } from '../../state/story/player/settings.js'
import type { Speed } from '../../state/story/story-clock.js'
import { prefs } from '../shell/prefs-here.js'
import { useStored } from '../shell/use-stored.js'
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

/** Speed and Real time, remembered in this browser and shared with Settings; a private window simply forgets them. */
export function usePlayerSettings(): Settings {
  const held = useStored(prefs.player)
  const change = useCallback((patch: Partial<PlayerSettings>) => {
    prefs.player.set({ ...prefs.player.get(), ...patch })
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
