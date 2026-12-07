import type { ReactElement } from 'react'

import type { Policy } from '../../state/policies/policy-rules.js'
import { Icon } from '../player/Icon.js'

export interface PolicyHeroProps {
  readonly policy: Policy
}

/** The agent in one line, its job in one sentence and up to three plain lines, all from its plan. */
export const PolicyHero = ({ policy }: PolicyHeroProps): ReactElement => (
  <section className="policy-hero" aria-label="What it does">
    <p className="eyebrow">{policy.about}</p>
    {policy.job === undefined ? null : <h2>{policy.job}</h2>}
    {policy.summary.length === 0 ? null : (
      <ul className="policy-summary">
        {policy.summary.map((line) => (
          <li key={line}>
            <Icon name="check" className="policy-icon" />
            {line}
          </li>
        ))}
      </ul>
    )}
  </section>
)
