import { useMemo, type ReactElement, type RefObject } from 'react'

import type { Reel } from '../../hooks/use-story.js'
import { listKeys } from '../../state/lists/list-keys.js'
import { chapterSegments, decisionAt, type Segment } from '../../state/story/player/segments.js'

export interface TimelineMarksProps {
  readonly reel: Reel
  readonly total: number
  readonly current: string | undefined
  readonly fill: RefObject<HTMLSpanElement | null>
}

const NAMED = 0.09

const at = (ms: number, total: number): string => `translateX(${String((ms / total) * 100)}%)`

const classOf = (segment: Segment, current: string | undefined, total: number): string =>
  [
    'segment',
    segment.chapter === current ? 'is-current' : '',
    (segment.end - segment.start) / total < NAMED ? 'is-tight' : '',
  ]
    .filter(Boolean)
    .join(' ')

/** A tick's key: its moment and the step in focus; two beats at one moment stay apart by their count. */
const tickKey = (beat: Reel['beats'][number]): string => `${String(beat.start)}/${beat.focus}`

/** The chapters, each named where its stretch fits the name, a tick per beat and the decision. */
export const TimelineMarks = ({ reel, total, current, fill }: TimelineMarksProps): ReactElement => {
  const segments = useMemo(() => chapterSegments(reel.beats), [reel.beats])
  const decision = decisionAt(reel.beats)
  const ticks = useMemo(() => listKeys(reel.beats, tickKey), [reel.beats])
  const now = segments.find(({ chapter }) => chapter === current)
  return (
    <div className="timeline-marks" aria-hidden="true">
      {now === undefined ? null : (
        <span
          className="segment-band"
          style={{
            transform: `${at(now.start, total)} scaleX(${String((now.end - now.start) / total)})`,
          }}
        />
      )}
      <span className="timeline-fill" ref={fill} />
      {segments.map((segment) => (
        <span
          key={segment.first}
          className={classOf(segment, current, total)}
          style={{ transform: at(segment.start, total) }}
        >
          <span className="segment-name" data-segment-name="yes">
            {segment.chapter}
          </span>
        </span>
      ))}
      {reel.beats.map((beat, index) => (
        <span
          key={ticks[index]}
          className={index === decision ? 'tick is-decision' : 'tick'}
          data-tick={index === decision ? 'decision' : 'beat'}
          style={{ transform: at(beat.start, total) }}
        />
      ))}
    </div>
  )
}
