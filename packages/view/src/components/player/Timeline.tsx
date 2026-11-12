import { useEffect, useRef, type KeyboardEvent, type ReactElement } from 'react'

import type { PlayerModel, Reel } from '../../hooks/use-story.js'
import { clockWords } from '../../state/story/player/segments.js'
import { totalOf } from '../../state/story/timing.js'
import { TimelineMarks } from './TimelineMarks.js'

export interface TimelineProps {
  readonly reel: Reel
  readonly player: PlayerModel
  readonly index: number
}

const STEP = 100

/** Moves the progress, the range and the time words with the story clock, a frame at a time. */
const useFollow = (reel: Reel, total: number) => {
  const fill = useRef<HTMLSpanElement>(null)
  const range = useRef<HTMLInputElement>(null)
  const time = useRef<HTMLSpanElement>(null)
  const pressed = useRef(false)
  useEffect(() => {
    let frame = 0
    const draw = (): void => {
      const t = reel.now()
      fill.current?.style.setProperty('transform', `scaleX(${String(t / total)})`)
      if (range.current !== null && !pressed.current) range.current.value = String(Math.round(t))
      if (time.current !== null) time.current.textContent = clockWords(t)
      frame = requestAnimationFrame(draw)
    }
    draw()
    return () => {
      cancelAnimationFrame(frame)
    }
  }, [reel, total])
  return { fill, range, time, pressedRef: pressed }
}

const onArrow = (player: PlayerModel) => (event: KeyboardEvent<HTMLInputElement>) => {
  const by = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
  if (by === undefined) return
  event.preventDefault()
  event.stopPropagation()
  player.step(by)
}

const valueText = (reel: Reel, index: number): string =>
  `${reel.beats[index]?.chapter ?? ''} · beat ${String(index + 1)} of ${String(reel.beats.length)}`

export const Timeline = ({ reel, player, index }: TimelineProps): ReactElement => {
  const total = Math.max(1, totalOf(reel.beats))
  const { fill, range, time, pressedRef } = useFollow(reel, total)
  return (
    <div className="player-line">
      <div className="timeline">
        <TimelineMarks reel={reel} total={total} current={reel.beats[index]?.chapter} fill={fill} />
        <input
          ref={range}
          className="scrub"
          type="range"
          min={0}
          max={Math.round(total)}
          step={STEP}
          defaultValue={0}
          aria-label="Story position"
          aria-valuetext={valueText(reel, index)}
          onPointerDown={() => {
            pressedRef.current = true
          }}
          onPointerUp={() => {
            pressedRef.current = false
          }}
          onPointerCancel={() => {
            pressedRef.current = false
          }}
          onChange={(event) => {
            player.seek(Number(event.currentTarget.value))
          }}
          onKeyDown={onArrow(player)}
        />
      </div>
      <p className="player-time" data-time="yes">
        <span ref={time}>0:00</span> / {clockWords(total)}
      </p>
    </div>
  )
}
