import { useCallback, useEffect, useRef, useState } from 'react'

import { durationMs } from '../../data/duration.js'

export interface Presenter {
  readonly on: boolean
  /** No pointer or key for --duration-idle: the bar fades and the cursor hides. */
  readonly idle: boolean
  readonly toggle: () => void
  /** Leaves presenter mode; false when it was not on, so Escape can do its other work. */
  readonly leave: () => boolean
}

const WAKERS = ['pointermove', 'pointerdown', 'keydown'] as const

const idleAfter = (): number =>
  durationMs(getComputedStyle(document.documentElement).getPropertyValue('--duration-idle'))

const enterFullScreen = (): void => {
  document.documentElement.requestFullscreen().catch(() => undefined)
}

const leaveFullScreen = (): void => {
  if (document.fullscreenElement !== null) document.exitFullscreen().catch(() => undefined)
}

/** Watches for --duration-idle without the mouse or a key while presenting. */
const useIdle = (on: boolean): boolean => {
  const [idle, setIdle] = useState(false)
  useEffect(() => {
    if (!on) return undefined
    let timer = 0
    const wake = (): void => {
      setIdle(false)
      window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        setIdle(true)
      }, idleAfter())
    }
    wake()
    for (const name of WAKERS) document.addEventListener(name, wake)
    return () => {
      window.clearTimeout(timer)
      setIdle(false)
      for (const name of WAKERS) document.removeEventListener(name, wake)
    }
  }, [on])
  return idle
}

/** Full screen, 16:9 on black; a browser that refuses full screen keeps the layout in the window. */
export function usePresenter(allowed: boolean): Presenter {
  const [wanted, setWanted] = useState(false)
  const [wasAllowed, setWasAllowed] = useState(allowed)
  if (allowed !== wasAllowed) {
    setWasAllowed(allowed)
    if (!allowed) setWanted(false)
  }
  const on = wanted && allowed
  const shown = useRef(false)
  useEffect(() => {
    const onChange = (): void => {
      if (document.fullscreenElement !== null) shown.current = true
      else if (shown.current) {
        shown.current = false
        setWanted(false)
      }
    }
    document.addEventListener('fullscreenchange', onChange)
    return () => {
      document.removeEventListener('fullscreenchange', onChange)
    }
  }, [])
  useEffect(() => {
    if (!on) leaveFullScreen()
  }, [on])
  const toggle = useCallback(() => {
    if (!on) enterFullScreen()
    setWanted(!on)
  }, [on])
  const leave = useCallback(() => {
    if (!on) return false
    setWanted(false)
    return true
  }, [on])
  return { on, idle: useIdle(on), toggle, leave }
}
