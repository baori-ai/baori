import type { ReactElement } from 'react'

import type { StepRailView } from '../../diagram/journey/step-rail.js'
import type { Part } from '../../state/parts/plan-parts.js'
import { Icon } from '../player/Icon.js'

export interface StepRailProps {
  /** The step the story is on, or nothing while the whole plan shows. */
  readonly rail: StepRailView | undefined
  readonly parts: readonly Part[]
}

const stepsIn = (parts: readonly Part[]): number =>
  parts.reduce((sum, part) => sum + part.steps.length, 0)

/** The whole plan in the rail: how many steps in how many parts, then the parts by name. */
const planFacts = (parts: readonly Part[]): ReactElement => (
  <>
    <p className="step-rail-heading" aria-live="polite" aria-atomic="true">
      {`${String(stepsIn(parts))} steps in ${String(parts.length)} parts`}
    </p>
    <ol className="step-rail-parts">
      {parts.map((part) => (
        <li key={part.number}>
          <span className="step-rail-number">{part.number}</span>
          {part.name}
        </li>
      ))}
    </ol>
  </>
)

/** The right rail: "Step N of M · Part", a progress bar named "Step N of M", the step's icon and its facts. */
export const StepRail = ({ rail, parts }: StepRailProps): ReactElement => (
  <aside className="step-rail" aria-label="This step" data-rail="yes" tabIndex={0}>
    {rail === undefined ? (
      planFacts(parts)
    ) : (
      <>
        <p className="step-rail-heading" aria-live="polite" aria-atomic="true">
          {rail.heading}
        </p>
        <div
          className="step-rail-bar"
          role="progressbar"
          aria-label={rail.label}
          aria-valuemin={1}
          aria-valuemax={rail.total}
          aria-valuenow={rail.number}
        >
          <span
            className="step-rail-fill"
            style={{ transform: `scaleX(${String(rail.number / rail.total)})` }}
          />
        </div>
        <span className="step-rail-tile">
          <Icon name={rail.icon} className="step-rail-icon" />
        </span>
        <ul className="step-rail-facts">
          {rail.facts.map((fact) => (
            <li key={fact}>{fact}</li>
          ))}
        </ul>
      </>
    )}
  </aside>
)
