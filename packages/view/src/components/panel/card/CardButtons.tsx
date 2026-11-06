import type { ReactElement } from 'react'

export interface CardButtonsProps {
  readonly closed: boolean
  readonly onApprove: () => void
  readonly onDecline: () => void
}

export const CardButtons = ({ closed, onApprove, onDecline }: CardButtonsProps): ReactElement => (
  <div className="card-buttons">
    <button type="button" className="approve" disabled={closed} onClick={onApprove}>
      Approve
    </button>
    <button type="button" className="decline" disabled={closed} onClick={onDecline}>
      Decline
    </button>
  </div>
)
