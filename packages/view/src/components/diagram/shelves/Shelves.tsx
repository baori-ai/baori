import type { ReactElement } from 'react'

import type { RunState } from '../../../state/run-state.js'
import { Bookshelf } from './Bookshelf.js'
import { Notebook } from './Notebook.js'

export interface ShelvesProps {
  readonly run: RunState
  readonly rehearsal: boolean
}

/** The notebook and the bookshelf beside the flow, drawn only for a run that used memory or knowledge or read a set in. */
export const Shelves = ({ run, rehearsal }: ShelvesProps): ReactElement | null => {
  const { notebook, bookshelf, shelfSynced } = run
  const read = shelfSynced ?? []
  if (notebook === undefined && bookshelf === undefined && read.length === 0) return null
  return (
    <div className="shelves">
      {notebook === undefined ? null : (
        <Notebook lines={notebook} rehearsal={rehearsal} now={run.lastAt} />
      )}
      {bookshelf === undefined && read.length === 0 ? null : (
        <Bookshelf searches={bookshelf ?? []} synced={read} />
      )}
    </div>
  )
}
