import type { ReactElement } from 'react'

import { LEARNED_WORDS, originText, type LearnedRow } from '../../state/learning/learned.js'

export interface LearnedFactsProps {
  readonly row: LearnedRow
}

/** Where a learned entry came from, its evidence, who approved it and its version. */
export const LearnedFacts = ({ row }: LearnedFactsProps): ReactElement => (
  <dl className="values">
    <dt>{LEARNED_WORDS.origin}</dt>
    <dd data-field="origin">{originText(row.origin)}</dd>
    <dt>{LEARNED_WORDS.evidence}</dt>
    <dd data-field="evidence">
      {row.evidence.length === 0 ? LEARNED_WORDS.noEvidence : row.evidence.join(', ')}
    </dd>
    <dt>{LEARNED_WORDS.approver}</dt>
    <dd data-field="approver">{row.approvedBy ?? LEARNED_WORDS.nobody}</dd>
    <dt>{LEARNED_WORDS.version}</dt>
    <dd data-field="version">{row.version}</dd>
  </dl>
)
