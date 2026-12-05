import type { ReactElement } from 'react'

import type { StepRule } from '../../state/policies/policy-rules.js'
import { Icon } from '../player/Icon.js'

export interface StepRulesProps {
  readonly rules: readonly StepRule[]
}

/** The rules on single steps, closed until asked: each step's number, name and rule words. */
export const StepRules = ({ rules }: StepRulesProps): ReactElement | null =>
  rules.length === 0 ? null : (
    <details className="rule-group step-rules">
      <summary>
        <Icon name="code" className="policy-icon" />
        Rules on single steps <span className="count">{rules.length}</span>
      </summary>
      <ol aria-label="Rules on single steps">
        {rules.map(({ number, title, words }) => (
          <li key={number} data-step={number}>
            <span className="step-number">{number}</span>
            <b>{title}</b>
            <span>{words}</span>
          </li>
        ))}
      </ol>
    </details>
  )
