import { useState, type ReactElement } from 'react'

import type { ViewState } from '../../state/view-state.js'
import { ReadAsSteps } from './ReadAsSteps.js'
import { ReadTheFile } from './ReadTheFile.js'

type Reading = 'steps' | 'file'

const READINGS: readonly (readonly [Reading, string])[] = [
  ['steps', 'Read as steps'],
  ['file', 'Read the file'],
]

export interface SourcePageProps {
  readonly state: ViewState
}

/** Source: the plan the Living view holds for its agent, read as steps or as the compiled plan file. */
export const SourcePage = ({ state }: SourcePageProps): ReactElement => {
  const [reading, setReading] = useState<Reading>('steps')
  const plan = state.agent === undefined ? undefined : state.plans[state.agent]?.plan
  return (
    <main className="page source-page" data-page="source">
      <header className="page-head source-head">
        <div>
          <h1 tabIndex={-1} data-page-title="source">
            Source
          </h1>
          <p className="lede">
            How {plan?.title ?? 'the agent'} is built, from its compiled plan: the plain words
            first, its one technical line under each.
          </p>
        </div>
        <div className="source-pick" role="group" aria-label="View">
          {READINGS.map(([id, name]) => (
            <button
              key={id}
              type="button"
              aria-pressed={reading === id}
              onClick={() => {
                setReading(id)
              }}
            >
              {name}
            </button>
          ))}
        </div>
      </header>
      {plan === undefined ? <p className="quiet-line">No agent plan has loaded yet.</p> : null}
      {plan !== undefined && reading === 'steps' ? <ReadAsSteps plan={plan} /> : null}
      {plan !== undefined && reading === 'file' ? <ReadTheFile plan={plan} /> : null}
    </main>
  )
}
