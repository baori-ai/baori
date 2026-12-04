import type { ReactElement } from 'react'

import type { AppModel } from '../../hooks/use-app.js'
import { actorWords } from '../../state/actor.js'
import type { RailRow } from '../../state/run-rows.js'
import { AgentChoice } from './AgentChoice.js'

export interface RunPickerProps {
  readonly model: AppModel
  /** The view shown alone (the framed pane and the story file), with no sidebar to name Baori. */
  readonly named?: boolean | undefined
}

const runLabel = (row: RailRow): string =>
  [row.agent, row.rank === 'rest' ? row.state : 'needs you', actorWords(row.actor), row.id]
    .filter((part) => part !== '')
    .join(' · ')

/**
 * The title bar's compact choice of agent and run, the same in the console and the framed pane: two labelled lists
 * with type to find, newest runs first and the runs that need you first. Choosing only shows; it never answers.
 */
export const RunPicker = ({ model, named = false }: RunPickerProps): ReactElement => {
  const { state, actions, rows } = model
  return (
    <div className="run-picker" data-picker="yes">
      {named ? (
        <span className="brand" data-brand="yes">
          Baori
        </span>
      ) : null}
      <AgentChoice model={model} />
      <label>
        <span>Run</span>
        <select
          aria-label="Run"
          data-run-choice="yes"
          value={state.runId ?? ''}
          onChange={(event) => {
            const row = rows.find(({ id }) => id === event.target.value)
            if (row !== undefined) void actions.select(row)
          }}
        >
          <option value="">Choose a run</option>
          {rows.map((row) => (
            <option key={row.id} value={row.id} data-run={row.id} data-state={row.state}>
              {runLabel(row)}
            </option>
          ))}
        </select>
      </label>
    </div>
  )
}
