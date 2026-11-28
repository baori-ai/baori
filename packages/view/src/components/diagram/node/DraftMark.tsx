import type { ReactElement } from 'react'

import { useDraft } from '../../../hooks/draft/use-draft.js'

export interface DraftMarkProps {
  readonly path: string
}

/** The word "draft" on a step that is not built and tested yet, and its reason for a screen reader. */
export const DraftMark = ({ path }: DraftMarkProps): ReactElement | null => {
  const step = useDraft()?.steps[path]
  if (step?.draft !== true) return null
  return (
    <>
      <span className="node-draft" aria-hidden="true">
        draft
      </span>
      <span className="sr-only">{step.speech}</span>
    </>
  )
}
