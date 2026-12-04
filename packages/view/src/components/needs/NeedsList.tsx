import type { ReactElement } from 'react'

import { eyebrowOf, type NeedItem } from '../../state/needs/needs-items.js'

export interface NeedsListProps {
  readonly items: readonly NeedItem[]
  readonly selected: string | undefined
  readonly onPick: (need: NeedItem) => void
}

/** Every question agents wait on, newest first: its agent, step and kind above it, one button each. */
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
        </button>
      </li>
    ))}
  </ul>
)
