import { useId, type ReactElement } from 'react'

import type { Learned } from '../../../hooks/learning/use-learned.js'
import type { LearnedRow } from '../../../state/learning/learned.js'
import { LessonRow } from './LessonRow.js'

export interface LessonGroupProps {
  readonly title: string
  readonly rows: readonly LearnedRow[]
  readonly learned: Learned
  readonly open: string | undefined
  readonly onOpen: (id: string) => void
}

/** One list of lessons, In use or Switched off, with how many it holds; left out when it holds none. */
export const LessonGroup = (props: LessonGroupProps): ReactElement | null => {
  const { title, rows } = props
  const titleId = useId()
  if (rows.length === 0) return null
  return (
    <section className="page-box lesson-group" aria-labelledby={titleId}>
      <h2 id={titleId}>{`${title} · ${String(rows.length)}`}</h2>
      <ul className="lesson-rows">
        {rows.map((row) => (
          <LessonRow
            key={row.id}
            row={row}
            learned={props.learned}
            open={props.open === row.id}
            onOpen={props.onOpen}
          />
        ))}
      </ul>
    </section>
  )
}
