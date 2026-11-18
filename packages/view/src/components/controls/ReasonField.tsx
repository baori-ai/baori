import { useId, type ReactElement } from 'react'

import { REASON_LIMIT } from '../../state/controls/controls.js'

export interface ReasonFieldProps {
  readonly reason: string
  readonly onReason: (reason: string) => void
}

/** The optional reason, at most 500 characters, kept as plain text. */
export const ReasonField = ({ reason, onReason }: ReasonFieldProps): ReactElement => {
  const id = useId()
  return (
    <>
      <label htmlFor={id}>Reason (optional)</label>
      <textarea
        id={id}
        maxLength={REASON_LIMIT}
        value={reason}
        data-control-reason="yes"
        onChange={(event) => {
          onReason(event.target.value)
        }}
      />
    </>
  )
}
