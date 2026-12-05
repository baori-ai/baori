import { useMemo, type ReactElement } from 'react'

import type { Plan } from '@baori/contract'

import { sentencesOf } from '../../diagram/explain.js'
import { planParts } from '../../state/parts/plan-parts.js'
import { ReadPart } from './ReadPart.js'

export interface ReadAsStepsProps {
  readonly plan: Plan
}

/** The plan's numbered steps in their parts, from the one parts derivation the stage and Policies share. */
export const ReadAsSteps = ({ plan }: ReadAsStepsProps): ReactElement => {
  const parts = useMemo(() => planParts(plan), [plan])
  const sentences = useMemo(() => sentencesOf(plan), [plan])
  return (
    <div className="read-steps">
      {parts.map((part) => (
        <ReadPart key={part.number} part={part} sentences={sentences} />
      ))}
    </div>
  )
}
