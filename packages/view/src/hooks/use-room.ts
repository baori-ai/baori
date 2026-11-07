import { useEffect, useState, type RefObject } from 'react'

const LEAST = 0.66

/** The scale that fits the drawing to its stage, never above one or below what stays readable. */
export function useFit(stage: RefObject<HTMLElement | null>, width: number): number {
  const [room, setRoom] = useState(0)
  useEffect(() => {
    const element = stage.current
    if (element === null) return undefined
    const observer = new ResizeObserver(() => {
      setRoom(element.clientWidth)
    })
    observer.observe(element)
    return () => {
      observer.disconnect()
    }
  }, [stage])
  if (room === 0 || width === 0) return 1
  return Math.max(LEAST, Math.min(1, room / width))
}
