import type { ReactElement } from 'react'

import type { Frame } from '../../state/story/frame/frames.js'
import { FrameList } from './FrameList.js'

export interface CreditsCardProps {
  readonly frame: Frame
  readonly onAgain: () => void
}

const builders = ({ team, owner }: Frame): ReactElement | null =>
  team === undefined && owner === undefined ? null : (
    <>
      <p className="card-eyebrow frame-eyebrow" data-frame="eyebrow">
        Built by
      </p>
      {team === undefined ? null : (
        <h2 className="frame-title" data-frame="title">
          The {team} team
        </h2>
      )}
      {owner === undefined ? null : (
        <p className="frame-owned" data-frame="owned">
          {owner} · owner
        </p>
      )}
    </>
  )

/** The story's credits: who built the agent and what they designed in, from the plan. */
export const CreditsCard = ({ frame, onAgain }: CreditsCardProps): ReactElement => (
  <section className="card frame-card" data-card="credits" aria-label="Credits">
    {builders(frame)}
    <FrameList heading="Designed in" items={frame.designed} />
    <p className="frame-baori" data-frame="baori">
      Built with Baori
    </p>
    <button type="button" className="frame-button" onClick={onAgain}>
      Watch again
    </button>
  </section>
)
