import type { ReactElement } from 'react'

import type { AppModel } from '../../hooks/use-app.js'

export interface AgentChoiceProps {
  readonly model: AppModel
}

/** The title bar's agent list: choosing one draws its plan. */
export const AgentChoice = ({ model }: AgentChoiceProps): ReactElement => {
  const { state, dispatch } = model
  return (
    <label>
      <span>Agent</span>
      <select
        aria-label="Agent"
        value={state.agent ?? ''}
        onChange={(event) => {
          dispatch({ type: 'chooseAgent', agent: event.target.value })
        }}
      >
        {state.agent === undefined ? <option value="">Choose an agent</option> : null}
        {state.agents.map(({ agent }) => (
          <option key={agent} value={agent}>
            {agent}
          </option>
        ))}
      </select>
    </label>
  )
}
