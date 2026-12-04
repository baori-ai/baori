import { useEffect, useId, useRef, useState, type ReactElement } from 'react'

import { cleanReason, moveName, type Move } from '../../state/controls/controls.js'
import { ConfirmButtons } from './ConfirmButtons.js'
import { keepTab } from './keep-tab.js'
import { ReasonField } from './ReasonField.js'
import { RowList } from './RowList.js'

export interface ControlConfirmProps {
  readonly move: Move
  readonly onConfirm: (reason: string) => void
  readonly onCancel: () => void
}

/**
 * Stop or Emergency stop, asked first: the action's row of the B7 table in its exact words, an optional reason, and
 * Cancel, which takes the focus, so Emergency stop is never the default. Tab stays inside until it closes.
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
        keepTab(event)
      }}
    >
      <h2 className="reconfirm-title" id={titleId}>
        Apply {moveName(move)}?
      </h2>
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
