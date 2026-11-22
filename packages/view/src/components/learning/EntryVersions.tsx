import type { ReactElement } from 'react'

import {
  LEARNED_WORDS,
  originText,
  stateText,
  type OpenVersions,
} from '../../state/learning/learned.js'

export interface EntryVersionsProps {
  readonly id: string
  readonly versions: OpenVersions
}

/** The earlier versions of one learned entry, newest first, each with its state, origin and approver in words. */
export const EntryVersions = ({ id, versions }: EntryVersionsProps): ReactElement => (
  <div id={id} className="entry-versions" data-versions={versions.status}>
    {versions.status === 'loading' ? <p role="status">{LEARNED_WORDS.versionsLoading}</p> : null}
    {versions.status === 'error' ? <p role="alert">{LEARNED_WORDS.versionsError}</p> : null}
    {versions.status === 'open' ? (
      <ol className="lesson-list" aria-label={LEARNED_WORDS.versions}>
        {versions.rows.map((row) => (
          <li key={row.version} data-version={row.version}>
            {`${LEARNED_WORDS.version} ${String(row.version)}: ${stateText(row.state)}, ${originText(row.origin)}, ` +
              `${LEARNED_WORDS.approver.toLowerCase()} ${row.approvedBy ?? LEARNED_WORDS.nobody}, ${row.at}`}
          </li>
        ))}
      </ol>
    ) : null}
  </div>
)
