import type { ReactElement } from 'react'

import type { Frame } from '../../state/story/frame/frames.js'

export interface CreditsCardProps {
  readonly frame: Frame
  readonly onAgain: () => void
}

/** Who built the agent: the plan owner's team, else the agent's own name. */
const builtBy = ({ team, title }: Frame): string =>
  team === undefined ? `Built by ${title}` : `Built by the ${team} team`

/** The story's closing card: only who built it, and Watch again. */
export const CreditsCard = ({ frame, onAgain }: CreditsCardProps): ReactElement => (
  <section className="card frame-card" data-card="credits" aria-label="Credits">
    <h2 className="frame-title" data-frame="built">
      {builtBy(frame)}
    </h2>
    <button type="button" className="frame-button" onClick={onAgain}>
      Watch again
    </button>
  </section>
)
