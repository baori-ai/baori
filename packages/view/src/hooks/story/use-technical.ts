import { useCallback, useState } from 'react'

const KEY = 'baori.view.technical'

const remembered = (): boolean => {
  try {
    return localStorage.getItem(KEY) === 'on'
  } catch {
    return false
  }
}

const remember = (on: boolean): void => {
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    return
  }
}

export interface Technical {
  readonly on: boolean
  readonly toggle: () => void
}

/** Baori's technical drawing as a switch, remembered in this browser: off tells runs as stories. */
export function useTechnical(): Technical {
  const [on, setOn] = useState(remembered)
  const toggle = useCallback(() => {
    setOn((was) => {
      remember(!was)
      return !was
    })
  }, [])
  return { on, toggle }
}
