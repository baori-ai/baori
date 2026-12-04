import type { ReactElement } from 'react'

import type { StepRailView } from '../../diagram/journey/step-rail.js'
import { Icon } from '../player/Icon.js'

export interface StepRailProps {
  readonly rail: StepRailView
}

/** The right rail: "Step N of M · Part", a progress bar named "Step N of M", the step's icon and its facts. */
export const StepRail = ({ rail }: StepRailProps): ReactElement => (
  <aside className="step-rail" aria-label="This step" data-rail="yes">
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
    <Icon name={rail.icon} className="step-rail-icon" />
    <ul className="step-rail-facts">
      {rail.facts.map((fact) => (
        <li key={fact}>{fact}</li>
      ))}
    </ul>
  </aside>
)
