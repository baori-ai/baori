import type { ReactElement } from 'react'

import { realClock } from '../data/clock.js'
import { useApp } from '../hooks/use-app.js'
import { Rail } from './Rail.js'
import { SidePanel } from './panel/SidePanel.js'
import { Workspace } from './Workspace.js'

export const App = (): ReactElement => {
  const model = useApp()
  const { state, dispatch, actions, plan, rows } = model
  return (
    <div className="app">
      <Rail
        agents={state.agents}
        rows={rows}
        onAgent={(agent) => {
          dispatch({ type: 'chooseAgent', agent })
        }}
        onRun={(row) => {
          void actions.select(row)
        }}
        {...(state.agent === undefined ? {} : { agent: state.agent })}
        {...(state.runId === undefined ? {} : { runId: state.runId })}
      />
      <Workspace model={model} />
      {state.panel === undefined ? null : (
        <SidePanel
          state={state}
          path={state.panel}
          actions={actions}
          clock={realClock}
          dispatch={dispatch}
          {...(plan === undefined ? {} : { plan })}
        />
      )}
    </div>
  )
}
