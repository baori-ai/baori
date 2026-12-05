import { useMemo, type ReactElement } from 'react'

import type { Plan } from '@baori/contract'

import { planFile } from '../../state/source/plan-file.js'
import { Icon } from '../player/Icon.js'

export interface ReadTheFileProps {
  readonly plan: Plan
}

/** The compiled plan as a calm read-only file, each step's number in the margin of the line that opens it. */
export const ReadTheFile = ({ plan }: ReadTheFileProps): ReactElement => {
  const lines = useMemo(() => planFile(plan), [plan])
  return (
    <section className="page-box plan-file" aria-label="The compiled plan">
      <p className="plan-file-head">
        <span>
          <Icon name="file" className="policy-icon" />
          The compiled plan of {plan.title ?? plan.agent}, version {plan.version}
        </span>
        <span className="read-only">Read-only</span>
      </p>
      <pre tabIndex={0} aria-label="Plan file">
        <code>
          {lines.map(({ text, step }, at) => (
            <span key={at} className="file-line" data-line-step={step}>
              <span className="file-margin">{step}</span>
              <span data-line-text="yes">{text}</span>
            </span>
          ))}
        </code>
      </pre>
      <p className="plan-file-note">
        The numbers on the left are the step numbers in the living view.
      </p>
    </section>
  )
}
