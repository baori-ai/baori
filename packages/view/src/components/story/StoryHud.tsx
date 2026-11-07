import type { ReactElement } from 'react'

import type { Reel } from '../../hooks/use-story.js'
import type { RunState } from '../../state/run-state.js'
import { costWords } from '../../state/story/receipt/receipt-rows.js'
import { realDuration } from '../../state/story/words.js'
import { StoryTicket } from './StoryTicket.js'

export interface StoryHudProps {
  readonly reel: Reel
  readonly run: RunState
}

const speedWords = (reel: Reel): string =>
  reel.real
    ? 'Played in real time'
    : `Played at story speed · the real run took ${realDuration(reel.took)}`

const costNow = (run: RunState): string => {
  const said = costWords(run.cost, undefined)
  return said === 'No cost recorded' ? 'no cost yet' : said
}

export const StoryHud = ({ reel, run }: StoryHudProps): ReactElement => (
  <>
    <StoryTicket reel={reel} />
    <p className="story-honest">
      <span className="story-pill" data-speed="yes">
        {speedWords(reel)}
      </span>
      <span className="story-pill story-cost" data-cost="yes">
        {costNow(run)}
      </span>
    </p>
  </>
)
