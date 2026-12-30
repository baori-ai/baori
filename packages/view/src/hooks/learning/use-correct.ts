import { useState } from 'react'

import type { CorrectApi, Subject, TextRecord } from '../../data/learning/correct-api.js'

export const CORRECTED = 'Corrected. The next run reads the new text.'
export const CHANGED =
  'The record changed after you opened it, so nothing was corrected. This is its text now. Yours is kept below.'

/** What was found about one person. */
export interface FoundRecords {
  readonly subject: Subject
  readonly records: readonly TextRecord[]
}

/** Where a call of the page stands: running, and what it said last. */
export interface Call {
  readonly busy: boolean
  readonly said?: string
  readonly problem?: string
}

export interface Finding {
  readonly call: Call
  readonly found: FoundRecords | undefined
  readonly find: (subject: Subject) => void
}

export interface Correcting {
  readonly call: Call
  readonly seen: string
  readonly correct: (text: string) => void
}

const IDLE: Call = { busy: false }
const BUSY: Call = { busy: true }

const failed = (error: unknown): Call => ({
  busy: false,
  problem: error instanceof Error ? error.message : 'The guard did not answer.',
})

/** Reads what is remembered about a person. A failed read leaves no older person's records on the page. */
export const useFinding = (api: CorrectApi): Finding => {
  const [call, setCall] = useState<Call>(IDLE)
  const [found, setFound] = useState<FoundRecords | undefined>(undefined)
  const find = (subject: Subject): void => {
    setCall(BUSY)
    setFound(undefined)
    api.show(subject).then(
      (records) => {
        setFound({ subject, records })
        setCall(IDLE)
      },
      (error: unknown) => {
        setCall(failed(error))
      },
    )
  }
  return { call, found, find }
}

/** Corrects one record, and takes the newer text as the one read when the record changed meanwhile. */
export const useCorrecting = (
  api: CorrectApi,
  subject: Subject,
  record: TextRecord,
): Correcting => {
  const [call, setCall] = useState<Call>(IDLE)
  const [seen, setSeen] = useState(record.text)
  const correct = (text: string): void => {
    setCall(BUSY)
    api.correct({ subject, record: { name: record.name, text: seen }, text }).then(
      (answer) => {
        const changed = 'current' in answer
        setSeen(changed ? answer.current : text)
        setCall(changed ? { busy: false, problem: CHANGED } : { busy: false, said: CORRECTED })
      },
      (error: unknown) => {
        setCall(failed(error))
      },
    )
  }
  return { call, seen, correct }
}
