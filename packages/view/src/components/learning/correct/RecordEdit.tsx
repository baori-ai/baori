import { useId, useState, type ReactElement } from 'react'

import type { CorrectApi, Subject, TextRecord } from '../../../data/learning/correct-api.js'
import { useCorrecting } from '../../../hooks/learning/use-correct.js'
import { CallSaid } from './CallSaid.js'

export interface RecordEditProps {
  readonly api: CorrectApi
  readonly subject: Subject
  readonly record: TextRecord
}

/** One remembered text beside the field for the text that replaces it. */
export const RecordEdit = ({ api, subject, record }: RecordEditProps): ReactElement => {
  const { call, seen, correct } = useCorrecting(api, subject, record)
  const [text, setText] = useState('')
  const field = useId()
  const usable = text.trim() !== '' && text !== seen && !call.busy
  return (
    <li className="learned-entry" data-record={record.name}>
      <dl className="values">
        <dt>{record.name}</dt>
        <dd data-record-seen="yes">{seen}</dd>
      </dl>
      <form
        className="field"
        onSubmit={(event) => {
          event.preventDefault()
          if (usable) correct(text)
        }}
      >
        <label htmlFor={field}>New text for {record.name}</label>
        <textarea
          id={field}
          value={text}
          onChange={(event) => {
            setText(event.target.value)
          }}
        />
        <div className="card-buttons">
          <button type="submit" disabled={!usable}>
            Correct this record
          </button>
        </div>
      </form>
      <CallSaid call={call} />
    </li>
  )
}
