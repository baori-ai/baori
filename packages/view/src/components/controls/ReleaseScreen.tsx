import { useEffect, useId, useRef, type ReactElement } from 'react'
import type { ControlRun } from '@baori/contract'

import type { HeldMove } from '../../data/controls-api.js'
import { HeldAct } from './HeldAct.js'

export interface ReleaseScreenProps {
  readonly runs: readonly ControlRun[]
  readonly busy: boolean
  readonly onAct: (move: HeldMove, runs: readonly string[]) => void
  readonly onClose: () => void
}

/** The held runs after Undo emergency stop, oldest first: each released or cancelled, or all at once. */
export const ReleaseScreen = (screen: ReleaseScreenProps): ReactElement => {
  const title = useRef<HTMLHeadingElement>(null)
  const titleId = useId()
  useEffect(() => {
    title.current?.focus()
  }, [])
  return (
    <section
      className="reconfirm control-release"
      role="dialog"
      aria-labelledby={titleId}
      data-release-screen="yes"
      onKeyDown={(event) => {
        if (event.key === 'Escape') screen.onClose()
      }}
    >
      <h2 className="reconfirm-title" id={titleId} ref={title} tabIndex={-1}>
        Held runs
      </h2>
      <ul className="control-held">
        {screen.runs.map((run) => (
          <li key={run.id} data-held-run={run.id}>
            <span>{`${run.agent} ${run.id}`}</span>
            <HeldAct label="Release" move="release" runs={[run.id]} screen={screen} />
            <HeldAct label="Cancel" move="cancel" runs={[run.id]} screen={screen} />
          </li>
        ))}
      </ul>
      <div className="card-buttons">
        <HeldAct label="Release all" move="release" runs={[]} screen={screen} />
        <HeldAct label="Cancel all" move="cancel" runs={[]} screen={screen} />
        <button type="button" className="quiet" data-release-close="yes" onClick={screen.onClose}>
          Close
        </button>
      </div>
    </section>
  )
}
