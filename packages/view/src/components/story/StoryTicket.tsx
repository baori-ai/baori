import type { ReactElement } from 'react'

import type { Reel } from '../../hooks/use-story.js'
import { Icon } from '../player/Icon.js'

export interface StoryTicketProps {
  readonly reel: Reel
}

export const StoryTicket = ({ reel }: StoryTicketProps): ReactElement => {
  const t = reel.now()
  const landed = reel.beats.filter(({ start, travel }) => start + travel <= t)
  const stamps = landed.flatMap(({ stamps: held }) => held)
  return (
    <section className="story-ticket" aria-label="The ticket">
      <p className="story-ticket-name" data-ticket-name="yes">
        {reel.ticket}
      </p>
      {stamps.length === 0 ? null : (
        <ul className="story-stamps">
          {stamps.map(({ text, tone }, at) => (
            <li
              key={`${String(at)}-${text}`}
              className={`story-stamp tone-${tone}`}
              data-ticket-stamp={text}
            >
              {tone === 'untrusted' ? <Icon name="alert" className="untrusted-icon" /> : null}
              {text}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
