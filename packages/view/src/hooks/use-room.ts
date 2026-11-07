import { useEffect, useState, type RefObject } from 'react'

import type { Room } from '../diagram/stage/frame.js'

const NOT_MEASURED: Room = { width: 0, height: 0 }

const sidePadding = (style: CSSStyleDeclaration, start: string, end: string): number =>
  Number.parseFloat(style.getPropertyValue(start)) + Number.parseFloat(style.getPropertyValue(end))

/** The stage's room inside its padding, read on a resize only, so nothing is measured per event. */
export function useRoom(stage: RefObject<HTMLElement | null>): Room {
  const [room, setRoom] = useState(NOT_MEASURED)
  useEffect(() => {
    const element = stage.current
    if (element === null) return undefined
    const observer = new ResizeObserver(() => {
      const style = getComputedStyle(element)
      setRoom({
        width: element.clientWidth - sidePadding(style, 'padding-left', 'padding-right'),
        height: element.clientHeight - sidePadding(style, 'padding-top', 'padding-bottom'),
      })
    })
    observer.observe(element)
    return () => {
      observer.disconnect()
    }
  }, [stage])
  return room
}
