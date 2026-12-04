import { useState } from 'react'

import type { MotionChoice, ThemeChoice } from '../../state/look/look.js'
import { allKept } from '../../state/look/prefs.js'
import type { PlayerSettings } from '../../state/story/player/settings.js'
import { prefs } from './prefs-here.js'
import type { LookModel } from './use-look.js'
import { useStored } from './use-stored.js'

export interface SettingPicks {
  readonly player: PlayerSettings
  readonly technical: boolean
  readonly personality: boolean
  /** True once the browser would not keep a choice: every choice still applies for the visit. */
  readonly lost: boolean
  readonly theme: (theme: ThemeChoice) => void
  readonly motion: (motion: MotionChoice) => void
  readonly playback: (patch: Partial<PlayerSettings>) => void
  readonly words: (technical: boolean) => void
  readonly bao: (personality: boolean) => void
}

/** Every choice on Settings, on the shared preferences the player bar and the header also show. */
export function useSettingPicks(look: LookModel): SettingPicks {
  const player = useStored(prefs.player)
  const technical = useStored(prefs.technical)
  const personality = useStored(prefs.personality)
  const [lost, setLost] = useState(() => !allKept(prefs))
  const kept = (ok: boolean): void => {
    if (!ok) setLost(true)
  }
  return {
    player,
    technical,
    personality,
    lost,
    theme: (theme) => {
      kept(look.pickTheme(theme))
    },
    motion: (motion) => {
      kept(look.pickMotion(motion))
    },
    playback: (patch) => {
      kept(prefs.player.set({ ...prefs.player.get(), ...patch }))
    },
    words: (on) => {
      kept(prefs.technical.set(on))
    },
    bao: (on) => {
      kept(prefs.personality.set(on))
    },
  }
}
