import type { ReactElement } from 'react'

import type { Typed } from '../../../../state/answer.js'

export interface NeedFieldsProps {
  readonly needs: readonly string[]
  readonly typed: Typed
  readonly onType: (typed: Typed) => void
}

/** One text input per field a settled write must give, with the reason it is asked. */
export const NeedFields = ({ needs, typed, onType }: NeedFieldsProps): ReactElement | null =>
  needs.length === 0 ? null : (
    <>
      <p className="card-condition">If it happened, give what it answered: later steps read it.</p>
      {needs.map((field) => (
        <div className="field" key={field}>
          <label htmlFor={`need-${field}`}>What the write gave as {field}</label>
          <input
            id={`need-${field}`}
            type="text"
            autoComplete="off"
            value={typed[field] ?? ''}
            onChange={(event) => {
              onType({ ...typed, [field]: event.target.value })
            }}
          />
        </div>
      ))}
    </>
  )
