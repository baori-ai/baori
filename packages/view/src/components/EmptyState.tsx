import type { ReactElement } from 'react'

export interface EmptyStateProps {
  readonly onPlay: () => void
}

export const EmptyState = ({ onPlay }: EmptyStateProps): ReactElement => (
  <div className="empty" data-empty="yes">
    <p className="empty-line">
      Press Play to send a sample through this agent and watch every step, on fakes.
    </p>
    <button type="button" className="play" onClick={onPlay}>
      Play
    </button>
  </div>
)
