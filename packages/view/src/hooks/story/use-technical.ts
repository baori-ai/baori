import { useCallback } from 'react'

import { prefs } from '../shell/prefs-here.js'
import { useStored } from '../shell/use-stored.js'

export interface Technical {
  readonly on: boolean
  readonly toggle: () => void
}

/**
 * Baori's technical drawing as a switch, remembered in this browser under baori.view.technical: off tells runs as
 * stories. Settings' Words choice is the same switch.
 */
export function useTechnical(): Technical {
  const on = useStored(prefs.technical)
  const toggle = useCallback(() => {
    prefs.technical.set(!prefs.technical.get())
  }, [])
  return { on, toggle }
}
