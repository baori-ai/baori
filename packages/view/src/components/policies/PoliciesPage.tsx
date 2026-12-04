import { useMemo, useState, type ReactElement } from 'react'

import type { Plan } from '@baori/contract'

import type { ViewState } from '../../state/view-state.js'
import { AgentTabs } from './AgentTabs.js'
import { PolicyPanel } from './PolicyPanel.js'

const LEDE =
  'The rules each agent works by, read from its compiled plan. Baori checks them on every step, so an agent cannot go past them.'

const PANEL = 'policy-panel'

const plansOf = (state: ViewState): readonly Plan[] =>
  state.agents.flatMap(({ agent }) => {
    const plan = state.plans[agent]?.plan
    return plan === undefined ? [] : [plan]
  })

export interface PoliciesPageProps {
  readonly state: ViewState
}

/** Policies: one tab per agent whose plan the view holds, and that agent's rules from its plan only. */
export const PoliciesPage = ({ state }: PoliciesPageProps): ReactElement => {
  const plans = useMemo(() => plansOf(state), [state])
  const [chosen, setChosen] = useState(state.agent)
  const plan = plans.find(({ agent }) => agent === chosen) ?? plans[0]
  return (
    <main className="page policies-page" data-page="policies">
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="policies">
          Policies
        </h1>
        <p className="lede">{LEDE}</p>
      </header>
      {plan === undefined ? (
        <p className="quiet-line">No agent plan has loaded yet.</p>
      ) : (
        <>
          <AgentTabs
            tabs={plans.map(({ agent, title }) => ({ agent, name: title ?? agent }))}
            chosen={plan.agent}
            panel={PANEL}
            onChoose={setChosen}
          />
          <PolicyPanel id={PANEL} plan={plan} />
        </>
      )}
    </main>
  )
}
