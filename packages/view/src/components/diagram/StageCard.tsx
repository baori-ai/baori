import type { ReactElement, ReactNode } from 'react'

export interface StageCardProps {
  readonly name: string
  readonly children: ReactNode
  /** The story is only watched on the big screen, so Tab passes the card by; the mouse still scrolls it. */
  readonly still: boolean
}

/** The box a card on the stage scrolls in when it is longer than its place, also with the arrow keys alone. */
export const StageCard = ({ name, children, still }: StageCardProps): ReactElement => (
  <div className="stage-card-box" role="group" aria-label={name} tabIndex={still ? -1 : 0}>
    {children}
  </div>
)
