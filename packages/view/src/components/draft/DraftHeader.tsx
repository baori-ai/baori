import type { ReactElement } from 'react'

import { useDraft } from '../../hooks/draft/use-draft.js'

/** "N of M steps built and tested", shown only while a test feed answers. */
export const DraftHeader = (): ReactElement | null => {
  const view = useDraft()
  return view === undefined ? null : (
    <span className="header-draft" data-draft-header="yes">
      {view.header}
    </span>
  )
}
