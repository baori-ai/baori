import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { plainKind, type PlainStatus } from '../../../diagram/journey/plain-words.js'
import { stepIcon } from '../../../diagram/journey/step-icons.js'
import { titleOf } from '../../../diagram/words.js'
import { UntrustedMark } from '../UntrustedMark.js'
import { JourneyChip } from './JourneyChip.js'
import { JourneyGate } from './JourneyGate.js'
import { StepGlyph } from './StepGlyph.js'

export interface JourneyFaceProps {
  readonly step: Step
  readonly status: PlainStatus
  /** The step read text the ticket brought in, which no step may obey. */
  readonly untrusted?: boolean
  /** The title of the fallback that took over when this step failed. */
  readonly fallback?: string | undefined
}

/** A step's face: its kind, or the fallback that took over in its place, its title and status. */
export const JourneyFace = ({
  step,
  status,
  untrusted,
  fallback,
}: JourneyFaceProps): ReactElement => {
  if (step.kind === 'gate') return <JourneyGate step={step} status={status} />
  return (
    <>
      <span className="journey-head">
        <StepGlyph icon={stepIcon(step)} />
        {fallback === undefined ? (
          <span className="journey-kind">{plainKind(step)}</span>
        ) : (
          <span className="journey-fallback" data-journey="fallback">
            Fallback: {fallback}
          </span>
        )}
      </span>
      <span className={fallback === undefined ? 'journey-title' : 'journey-title is-short'}>
        {titleOf(step)}
      </span>
      <span className="journey-chips">
        <JourneyChip status={status} />
        {untrusted === true ? <UntrustedMark where="journey" /> : null}
      </span>
    </>
  )
}
