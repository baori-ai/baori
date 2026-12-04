import { useLayoutEffect, useSyncExternalStore } from 'react'

import {
  applyLook,
  computerReduces,
  motionReduced,
  REDUCE_QUERY,
  type MotionChoice,
  type ThemeChoice,
} from '../../state/look/look.js'
import { prefs } from './prefs-here.js'
import { useStored } from './use-stored.js'

export interface LookModel {
  readonly theme: ThemeChoice
  readonly motion: MotionChoice
  readonly pickTheme: (theme: ThemeChoice) => boolean
  readonly pickMotion: (motion: MotionChoice) => boolean
}

const hasMedia = (): boolean => typeof globalThis.matchMedia === 'function'

const listenReduce = (listener: () => void): (() => void) => {
  if (!hasMedia()) return () => undefined
  const query = globalThis.matchMedia(REDUCE_QUERY)
  query.addEventListener('change', listener)
  return () => {
    query.removeEventListener('change', listener)
  }
}

const reducesNow = (): boolean =>
  computerReduces(hasMedia() ? (query) => globalThis.matchMedia(query) : undefined)

/** The theme and the movement chosen on Settings, applied to the root at once and kept in this browser. */
export function useLook(): LookModel {
  const theme = useStored(prefs.theme)
  const motion = useStored(prefs.motion)
  const reduces = useSyncExternalStore(listenReduce, reducesNow, () => false)
  useLayoutEffect(() => {
    applyLook(document.documentElement, { theme, reduced: motionReduced(motion, reduces) })
  }, [theme, motion, reduces])
  return { theme, motion, pickTheme: prefs.theme.set, pickMotion: prefs.motion.set }
}
