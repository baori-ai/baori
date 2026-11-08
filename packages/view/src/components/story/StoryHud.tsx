import type { ReactElement } from 'react'

import type { Reel } from '../../hooks/use-story.js'
import type { RunState } from '../../state/run-state.js'
import { speedWords } from '../../state/story/player/speed-words.js'
import { costWords } from '../../state/story/receipt/receipt-rows.js'
import { StoryTicket } from './StoryTicket.js'

export interface StoryHudProps {
  readonly reel: Reel
  readonly run: RunState
  readonly speed: number
}

const costNow = (run: RunState): string => {
  const said = costWords(run.cost, undefined)
  return said === 'No cost recorded' ? 'no cost yet' : said
}

export const StoryHud = ({ reel, run, speed }: StoryHudProps): ReactElement => (
  <>
    <StoryTicket reel={reel} />
    <p className="story-honest">
      <span className="story-pill" data-speed="yes">
        {speedWords({ real: reel.real, speed, took: reel.took })}
      </span>
      <span className="story-pill story-cost" data-cost="yes">
        {costNow(run)}
      </span>
    </p>
  </>
)
