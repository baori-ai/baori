import { useRef } from 'react'

export const Field = () => {
  const input = useRef<HTMLInputElement>(null)
  const timer = useRef<number | undefined>(undefined)
  const seen = useRef(new Map<string, number>())
  return <input ref={input} data-seen={seen.current.size} data-timer={timer.current} />
}
