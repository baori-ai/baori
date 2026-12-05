import type { ReactElement } from 'react'

import type { Frame } from '../../state/story/frame/frames.js'
import { FrameList } from './FrameList.js'

export interface TitleCardProps {
  readonly frame: Frame
  readonly waiting: boolean
  readonly onPlay: () => void
}

const riskWords = ({ risk, riskDrivers }: Frame): string | undefined => {
  if (risk === undefined) return undefined
  return riskDrivers.length === 0 ? `risk ${risk}` : `risk ${risk}: ${riskDrivers.join(', ')}`
}

const ownedWords = (frame: Frame): string | undefined => {
  const owner = frame.owner === undefined ? undefined : `Owned by ${frame.owner}`
  const parts = [owner, riskWords(frame)].filter((part) => part !== undefined)
  return parts.length === 0 ? undefined : parts.join(' · ')
}

/** The story's title card: the agent, its job, its owner and what it promises, from the plan. */
export const TitleCard = ({ frame, waiting, onPlay }: TitleCardProps): ReactElement => {
  const owned = ownedWords(frame)
  return (
    <section className="card frame-card" data-card="title" aria-label="Title">
      {frame.team === undefined ? null : (
        <p className="card-eyebrow frame-eyebrow" data-frame="eyebrow">
          An agent by the {frame.team} team
        </p>
      )}
      <h2 className="frame-title" data-frame="title">
        {frame.title}
      </h2>
      {frame.job === undefined ? null : (
        <p className="frame-job" data-frame="job">
          {frame.job}
        </p>
      )}
      <FrameList heading="What success looks like" items={frame.success} />
      <FrameList heading="What it must never do" items={frame.never} />
      {owned === undefined ? null : (
        <p className="frame-owned" data-frame="owned">
          {owned}
        </p>
      )}
      {waiting ? (
        <button type="button" className="frame-button" data-play-key="yes" onClick={onPlay}>
          Play the story
        </button>
      ) : null}
    </section>
  )
}
