import { useId, type ReactElement } from 'react'

import { guardCorrect } from '../../../data/learning/correct-api.js'
import { useFinding } from '../../../hooks/learning/use-correct.js'
import { CallSaid } from './CallSaid.js'
import { FindPerson } from './FindPerson.js'
import { RecordEdit } from './RecordEdit.js'

const api = guardCorrect()

/** Correct what an agent remembers about a person: find the person, then replace a remembered text. */
export const CorrectRecord = (): ReactElement => {
  const title = useId()
  const { call, found, find } = useFinding(api)
  return (
    <section className="learned" aria-labelledby={title} data-correct="yes">
      <h2 id={title} className="learned-title">
        Correct a record
      </h2>
      <p className="lede">
        Replace something an agent remembers about a person. You need the personal data right, and
        you confirm it is you each time.
      </p>
      <FindPerson busy={call.busy} onFind={find} />
      <CallSaid call={call} />
      {found?.records.length === 0 ? <p>No text is remembered about this person.</p> : null}
      <ul className="learned-rows">
        {found?.records.map((record) => (
          <RecordEdit key={record.name} api={api} subject={found.subject} record={record} />
        ))}
      </ul>
    </section>
  )
}
