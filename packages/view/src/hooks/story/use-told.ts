import type { Dispatch } from 'react'

import { realClock } from '../../data/clock.js'
import type { ViewAction } from '../../state/reduce-view.js'
import type { ViewState } from '../../state/view-state.js'
import { useRun } from '../use-run.js'
import { toldLive, useStory, type StoryModel } from '../use-story.js'
import { usePlayerKeys } from './use-player-keys.js'
import { usePresenter, type Presenter } from './use-presenter.js'
import { useSaveStory, type SaveStory } from './use-save-story.js'
import { useTechnical, type Technical } from './use-technical.js'

export interface Told {
  readonly technical: Technical
  readonly story: StoryModel
  readonly presenter: Presenter
  readonly save: SaveStory | undefined
}

/** The run as told: a live stream, or a story with its player and presenter mode. */
export function useTold(
  state: ViewState,
  refresh: () => Promise<void>,
  dispatch: Dispatch<ViewAction>,
): Told {
  const technical = useTechnical()
  const live = toldLive(state) && !technical.on
  const { runId, replay } = state
  useRun(
    { replay: replay || live, ...(runId === undefined ? {} : { runId }) },
    { clock: realClock, refresh },
    dispatch,
  )
  const story = useStory(state, { clock: realClock, refresh, live }, dispatch)
  const told = story.reel !== undefined && !technical.on
  const presenter = usePresenter(told)
  usePlayerKeys(
    story.reel === undefined || !told
      ? undefined
      : { reel: story.reel, player: story.player, presenter: presenter.toggle },
  )
  return { technical, story, presenter, save: useSaveStory(state, dispatch) }
}
