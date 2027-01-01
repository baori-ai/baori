import type { ReactElement } from 'react'

import type { RunState } from '../../../state/run-state.js'
import { Bookshelf } from './Bookshelf.js'
import { Notebook } from './Notebook.js'

export interface ShelvesProps {
  readonly run: RunState
  readonly rehearsal: boolean
  /** The story is only watched on the big screen, so Tab passes the shelves by; the mouse still scrolls them. */
  readonly still?: boolean | undefined
}

/** The notebook and the bookshelf beside the flow, drawn only for a run that used memory or knowledge or read a set in. */
export const Shelves = ({ run, rehearsal, still }: ShelvesProps): ReactElement | null => {
  const { notebook, bookshelf, shelfSynced } = run
  const read = shelfSynced ?? []
  if (notebook === undefined && bookshelf === undefined && read.length === 0) return null
  return (
    <section
      className="shelves"
      aria-label="What this run noted and looked up"
      data-shelves="yes"
      tabIndex={still === true ? -1 : 0}
    >
      {notebook === undefined ? null : (
        <Notebook lines={notebook} rehearsal={rehearsal} now={run.lastAt} />
      )}
      {bookshelf === undefined && read.length === 0 ? null : (
        <Bookshelf searches={bookshelf ?? []} synced={read} />
      )}
    </section>
  )
}
