import type { ReactElement } from 'react'

import { realClock } from '../data/clock.js'
import type { ControlsModel } from '../hooks/controls/use-controls.js'
import { api, type AppModel } from '../hooks/use-app.js'
import { KeyForm } from './key/KeyForm.js'
import { RailExtra } from './rail/RailExtra.js'
import { Rail } from './Rail.js'
import { useRunSearch } from './rail/use-run-search.js'
import { SidePanel } from './panel/SidePanel.js'
import { Workspace } from './Workspace.js'

export interface AppProps {
  readonly model: AppModel
  /** The view shown alone (the framed pane and the story file), where the rail names Baori. */
  readonly named?: boolean | undefined
  /** The page's one controls model, shared with the console sidebar. */
  readonly controls: ControlsModel
}

/** The Living view: the rail, the stage and the side panel, on the model the page holds. */
export const App = ({ model, named = false, controls }: AppProps): ReactElement => {
  const { state, dispatch, actions, plan, rows, presenter } = model
  const search = useRunSearch(api)
  return (
    <div
      className={presenter.on ? 'app is-presenting' : 'app'}
      data-app="yes"
      data-presenting={presenter.on ? 'yes' : undefined}
      data-idle={presenter.on && presenter.idle ? 'yes' : undefined}
    >
      {model.key.asking ? <KeyForm sentence={model.key.sentence} onGive={model.key.give} /> : null}
      <Rail
        agents={state.agents}
        rows={rows}
        search={search}
        onAgent={(agent) => {
          dispatch({ type: 'chooseAgent', agent })
        }}
        onRun={(row) => {
          void actions.select(row)
        }}
        agent={state.agent}
        runId={state.runId}
        extra={<RailExtra />}
        named={named}
      />
      <Workspace model={model} controls={controls} />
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
