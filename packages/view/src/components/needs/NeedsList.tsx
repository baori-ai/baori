import type { ReactElement } from 'react'

import { eyebrowOf, type NeedItem } from '../../state/needs/needs-items.js'
import { deadlineText } from '../../state/selectors.js'

export interface NeedsListProps {
  readonly items: readonly NeedItem[]
  readonly selected: string | undefined
  readonly onPick: (need: NeedItem) => void
}

/** How long the question stays open, in plain words, when the guard says. */
const leftOf = (need: NeedItem): string | undefined => {
  const at = need.expiresAt === undefined ? Number.NaN : Date.parse(need.expiresAt)
  return Number.isNaN(at) ? undefined : deadlineText(at - Date.now())
}

/** Every question agents wait on, newest first: who asks and where above it, and the time left, one button each. */
export const NeedsList = ({ items, selected, onPick }: NeedsListProps): ReactElement => (
  <ul className="needs-list" aria-label="Waiting for you">
    {items.map((need) => (
      <li key={need.key}>
        <button
          type="button"
          aria-pressed={need.key === selected}
          data-need={need.kind}
          data-run={need.runId}
          onClick={() => {
            onPick(need)
          }}
        >
          <span className="eyebrow">{eyebrowOf(need)}</span>
          <span className="need-title">{need.title}</span>
          {leftOf(need) === undefined ? null : (
            <span className="need-left" data-need-left="yes">
              {leftOf(need)}
            </span>
          )}
        </button>
      </li>
    ))}
  </ul>
)
