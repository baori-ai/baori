import type { ReactElement } from 'react'

import type { Plan } from '@baori/contract'

import { policyRules } from '../../state/policies/policy-rules.js'
import { tryIt } from '../../state/policies/try-it.js'
import { PolicyHero } from './PolicyHero.js'
import { RuleGroups } from './RuleGroups.js'
import { StepRules } from './StepRules.js'
import { TryIt } from './TryIt.js'

export interface PolicyPanelProps {
  readonly id: string
  readonly plan: Plan
}

/** One agent's policies: its job, Try it where the plan allows it, and the calm rule list. */
export const PolicyPanel = ({ id, plan }: PolicyPanelProps): ReactElement => {
  const policy = policyRules(plan)
  const box = tryIt(plan)
  return (
    <div id={id} className="policy" role="tabpanel" aria-labelledby={`policy-tab-${plan.agent}`}>
      <PolicyHero policy={policy} />
      {box === undefined ? null : <TryIt key={plan.agent} box={box} />}
      <section className="policy-rules" aria-label="Rules">
        <RuleGroups groups={policy.groups} />
        <StepRules rules={policy.stepRules} />
      </section>
    </div>
  )
}
