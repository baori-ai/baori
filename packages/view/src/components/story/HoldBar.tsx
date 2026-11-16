import { useEffect, useRef, type ReactElement } from 'react'

import type { Reel } from '../../hooks/use-story.js'

export interface HoldBarProps {
  readonly reel: Reel
  readonly index: number
  readonly who: string | undefined
}

const SECOND = 1000

export const HoldBar = ({ reel, index, who }: HoldBarProps): ReactElement => {
  const bar = useRef<HTMLSpanElement>(null)
  const left = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    const beat = reel.beats[index]
    if (beat === undefined) return undefined
    const hold = Math.max(1, beat.duration - beat.travel)
    let frame = 0
    const draw = (): void => {
      const remaining = Math.max(0, beat.start + beat.duration - reel.now())
      const seconds = Math.ceil(remaining / SECOND)
      const share = Math.min(1, (reel.reduced ? seconds * SECOND : remaining) / hold)
      bar.current?.style.setProperty('transform', `scaleX(${String(share)})`)
      if (left.current !== null) left.current.textContent = String(seconds)
      frame = requestAnimationFrame(draw)
    }
    draw()
    return () => {
      cancelAnimationFrame(frame)
    }
  }, [reel, index])
  return (
    <div className="hold">
      <span className="hold-track" aria-hidden="true">
        <span className="hold-bar" data-hold-bar="yes" ref={bar} />
      </span>
      <p className="hold-line" data-hold="yes">
        {who === undefined
          ? 'Nobody answered; the time runs out in '
          : `${who}’s recorded answer plays in `}
        <span ref={left} />
        {' s.'}
      </p>
    </div>
  )
}
