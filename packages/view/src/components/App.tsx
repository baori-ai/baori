import type { ReactElement } from 'react'

import { realClock } from '../data/clock.js'
import { useApp } from '../hooks/use-app.js'
import { KeyForm } from './KeyForm.js'
import { Rail } from './Rail.js'
import { SidePanel } from './panel/SidePanel.js'
import { Workspace } from './Workspace.js'

export const App = (): ReactElement => {
  const model = useApp()
  const { state, dispatch, actions, plan, rows } = model
  return (
    <div className="app">
      {model.key.asking ? (
        <KeyForm
          {...(model.key.sentence === undefined ? {} : { sentence: model.key.sentence })}
          onGive={model.key.give}
        />
      ) : null}
      <Rail
        agents={state.agents}
        rows={rows}
        onAgent={(agent) => {
          dispatch({ type: 'chooseAgent', agent })
        }}
        onRun={(row) => {
          void actions.select(row)
        }}
        agent={state.agent}
        runId={state.runId}
      />
      <Workspace model={model} />
      {state.panel === undefined ? null : (
        <SidePanel
          state={state}
          path={state.panel}
          actions={actions}
          clock={realClock}
          dispatch={dispatch}
          plan={plan}
        />
      )}
    </div>
  )
}
