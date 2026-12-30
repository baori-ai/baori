import { useId, useState, type ReactElement } from 'react'

import type { Subject } from '../../../data/learning/correct-api.js'

export interface FindPersonProps {
  readonly busy: boolean
  readonly onFind: (subject: Subject) => void
}

/** Asks which person's records to show: what they are and their id. */
export const FindPerson = ({ busy, onFind }: FindPersonProps): ReactElement => {
  const [kind, setKind] = useState('customer')
  const [id, setId] = useState('')
  const [kindField, idField] = [useId(), useId()]
  const usable = kind.trim() !== '' && id.trim() !== '' && !busy
  return (
    <form
      className="field"
      onSubmit={(event) => {
        event.preventDefault()
        if (usable) onFind({ kind: kind.trim(), id: id.trim() })
      }}
    >
      <label htmlFor={kindField}>Kind of person</label>
      <input
        id={kindField}
        value={kind}
        onChange={(event) => {
          setKind(event.target.value)
        }}
      />
      <label htmlFor={idField}>Their id</label>
      <input
        id={idField}
        value={id}
        autoComplete="off"
        onChange={(event) => {
          setId(event.target.value)
        }}
      />
      <div className="card-buttons">
        <button type="submit" disabled={!usable}>
          Show what is remembered
        </button>
      </div>
    </form>
  )
}
