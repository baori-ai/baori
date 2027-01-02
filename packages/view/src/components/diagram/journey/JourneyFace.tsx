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
  readonly untrusted?: boolean | undefined
  /** The title of the fallback that took over when this step failed. */
  readonly fallback?: string | undefined
}

type Head = Pick<JourneyFaceProps, 'step' | 'untrusted' | 'fallback'>

/** The first line: the kind, the Untrusted mark in the kind's place, or the fallback that took over. */
const headOf = ({ step, untrusted, fallback }: Head): ReactElement => {
  if (fallback !== undefined)
    return (
      <span className="journey-fallback" data-journey="fallback">
        Fallback: {fallback}
      </span>
    )
  if (untrusted !== true) return <span className="journey-kind">{plainKind(step)}</span>
  return (
    <>
      <span className="sr-only">{plainKind(step)}</span>
      <UntrustedMark where="journey" />
    </>
  )
}

/**
 * A step's face: its kind, or the fallback that took over in its place, its title and status. The Untrusted mark stands
 * where it is whole: in the kind's place, or beside the status when the fallback fills the first line.
 */
export const JourneyFace = ({
  step,
  status,
  untrusted,
  fallback,
}: JourneyFaceProps): ReactElement => {
  if (step.kind === 'gate') return <JourneyGate step={step} status={status} />
  return (
    <>
      <span className="journey-head" data-journey-head="yes">
        {fallback === undefined ? <StepGlyph icon={stepIcon(step)} /> : null}
        {headOf({ step, untrusted, fallback })}
      </span>
      <span
        className={fallback === undefined ? 'journey-title' : 'journey-title is-short'}
        data-journey="title"
      >
        {titleOf(step)}
      </span>
      <span className="journey-chips">
        <JourneyChip status={status} />
        {untrusted === true && fallback !== undefined ? <UntrustedMark where="journey" /> : null}
      </span>
    </>
  )
}
