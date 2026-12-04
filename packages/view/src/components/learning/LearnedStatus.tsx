import type { ReactElement } from 'react'

import { LEARNED_WORDS, type LearnedStatus as Status } from '../../state/learning/learned.js'
import { QuietEmpty } from '../rail/QuietEmpty.js'

export interface LearnedStatusProps {
  readonly status: Status
  readonly more: boolean
  readonly onMore: () => void
}

/** The learned list's state in words: loading, empty, failed or partly loaded, with a retry or the next page. */
export const LearnedStatus = ({
  status,
  more,
  onMore,
}: LearnedStatusProps): ReactElement | null => {
  if (status === 'loading') return <p data-learned-loading="yes">{LEARNED_WORDS.loading}</p>
  if (status === 'empty') return <p data-empty="learned">{LEARNED_WORDS.empty}</p>
  if (status === 'ready')
    return more ? (
      <button type="button" className="fresh" onClick={onMore}>
        {LEARNED_WORDS.more}
      </button>
    ) : null
  return (
    <div className="learned-problem" data-learned-problem={status}>
      <QuietEmpty
        where="learned"
        sentence={status === 'error' ? LEARNED_WORDS.error : LEARNED_WORDS.partial}
        lead={status === 'partial' ? LEARNED_WORDS.partialLead : undefined}
      >
        <button type="button" className="fresh" onClick={onMore}>
          {LEARNED_WORDS.retry}
        </button>
      </QuietEmpty>
    </div>
  )
}
