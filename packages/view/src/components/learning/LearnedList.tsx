import { useId, type ReactElement } from 'react'

import { LEARNED_WORDS, focusKey, type LearnedState } from '../../state/learning/learned.js'
import type { Learned } from '../../hooks/learning/use-learned.js'
import { LearnedEntry } from './LearnedEntry.js'
import { LearnedStatus } from './LearnedStatus.js'

export interface LearnedListProps {
  readonly state: LearnedState
  readonly more: Learned['more']
  readonly toggleVersions: Learned['toggleVersions']
  readonly change: Learned['change']
}

const problemOf = (state: LearnedState, id: string): string | undefined =>
  state.focus === focusKey(id, 'undo') || state.focus === focusKey(id, 'off')
    ? state.problem
    : undefined

/** The learned list with its loading, empty, error and partial states, and the polite region that says each change. */
export const LearnedList = ({
  state,
  more,
  toggleVersions,
  change,
}: LearnedListProps): ReactElement => {
  const title = useId()
  return (
    <section className="learned" aria-labelledby={title} data-learned={state.status}>
      <h2 id={title} className="learned-title">
        {LEARNED_WORDS.title}
      </h2>
      <p className="sr-only" role="status" aria-live="polite" data-said="learned">
        {state.said}
      </p>
      {state.rows.length === 0 ? null : (
        <ul className="learned-rows">
          {state.rows.map((row) => (
            <LearnedEntry
              key={row.id}
              row={row}
              versions={state.versions?.id === row.id ? state.versions : undefined}
              busy={state.busy}
              focus={state.focus}
              problem={problemOf(state, row.id)}
              onVersions={toggleVersions}
              onChange={change}
            />
          ))}
        </ul>
      )}
      <LearnedStatus status={state.status} more={state.cursor !== ''} onMore={more} />
    </section>
  )
}
