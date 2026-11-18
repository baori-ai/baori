import type { ReactElement, RefObject } from 'react'

import { moveName, type Move } from '../../state/controls/controls.js'

export interface ConfirmButtonsProps {
  readonly move: Move
  readonly cancel: RefObject<HTMLButtonElement | null>
  readonly onCancel: () => void
  readonly onApply: () => void
}

/** Cancel first, so it takes the focus, then the action's own button. */
export const ConfirmButtons = ({
  move,
  cancel,
  onCancel,
  onApply,
}: ConfirmButtonsProps): ReactElement => (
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
