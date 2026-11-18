import { useEffect, useId, useRef, useState, type ReactElement, type RefObject } from 'react'

import {
  cleanReason,
  moveName,
  REASON_LIMIT,
  rowWords,
  type Move,
} from '../../state/controls/controls.js'

export interface ControlConfirmProps {
  readonly move: Move
  readonly onConfirm: (reason: string) => void
  readonly onCancel: () => void
}

interface ReasonProps {
  readonly reason: string
  readonly onReason: (reason: string) => void
}

/** The optional reason, at most 500 characters, kept as plain text. */
const ReasonField = ({ reason, onReason }: ReasonProps): ReactElement => {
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

/** The action's row of the B7 table, one column a line, so every outcome is read before the confirm. */
const RowList = ({ move }: { readonly move: Move }): ReactElement => (
  <ul className="control-row">
    {rowWords(move).map((words) => (
      <li key={words}>{words}</li>
    ))}
  </ul>
)

interface ConfirmButtonsProps {
  readonly move: Move
  readonly cancel: RefObject<HTMLButtonElement | null>
  readonly onCancel: () => void
  readonly onApply: () => void
}

/** Cancel first, so it takes the focus, then the action's own button. */
const ConfirmButtons = ({ move, cancel, onCancel, onApply }: ConfirmButtonsProps): ReactElement => (
  <div className="card-buttons">
    <button type="button" className="fresh" ref={cancel} onClick={onCancel}>
      Cancel
    </button>
    <button
      type="button"
      className="fresh control-danger"
      data-control-apply={move}
      onClick={onApply}
    >
      {moveName(move)}
    </button>
  </div>
)

/**
 * Stop or Emergency stop, asked first: the action's row of the B7 table in its exact words, an optional reason, and
 * Cancel, which takes the focus, so Emergency stop is never the default.
 */
export const ControlConfirm = ({
  move,
  onConfirm,
  onCancel,
}: ControlConfirmProps): ReactElement => {
  const [reason, setReason] = useState('')
  const cancel = useRef<HTMLButtonElement>(null)
  const titleId = useId()
  useEffect(() => {
    cancel.current?.focus()
  }, [])
  return (
    <section
      className="reconfirm control-confirm"
      role="dialog"
      aria-labelledby={titleId}
      data-control-confirm={move}
      onKeyDown={(event) => {
        if (event.key === 'Escape') onCancel()
      }}
    >
      <h3 className="reconfirm-title" id={titleId}>
        Apply {moveName(move)}?
      </h3>
      <RowList move={move} />
      <ReasonField reason={reason} onReason={setReason} />
      <ConfirmButtons
        move={move}
        cancel={cancel}
        onCancel={onCancel}
        onApply={() => {
          onConfirm(cleanReason(reason))
        }}
      />
    </section>
  )
}
