import { useCallback, useState, type Dispatch } from 'react'

import { realClock } from '../../data/clock.js'
import { readStored } from '../../data/sse.js'
import { fillStory, storyTemplate } from '../../data/story-file.js'
import { drawnPlan, type ViewAction } from '../../state/reduce-view.js'
import { calledModel } from '../../state/run-rows.js'
import type { ViewState } from '../../state/view-state.js'
import { urlOf } from './telling-types.js'

export interface SaveStory {
  readonly saving: boolean
  readonly save: () => void
}

const download = (html: string, name: string): void => {
  const address = URL.createObjectURL(new Blob([html], { type: 'text/html' }))
  const link = document.createElement('a')
  link.href = address
  link.download = name
  link.click()
  realClock.after(1000, () => {
    URL.revokeObjectURL(address)
  })
}

const REAL_MODEL =
  'This run called a real model, so it is not saved as a story. Run it on fakes to save one.'

/** Writes this replay as one story file: only a run on fakes that called no real model is offered. */
const storyOf = async (state: ViewState): Promise<void> => {
  const row = state.runs.find(({ id }) => id === state.runId)
  const plan = drawnPlan(state)
  if (row === undefined || plan === undefined) return
  const [template, events] = await Promise.all([
    storyTemplate(),
    readStored({ url: urlOf(row.id), from: 0, clock: realClock }),
  ])
  if (events.some((event) => event.type === 'CUSTOM' && event.name === 'model.attempt'))
    throw new Error(REAL_MODEL)
  const story = { version: 1 as const, agent: row.agent, run: row, plan, events }
  download(fillStory(template, story), `${row.agent}-story-${row.id}.html`)
}

const NOT_ANSWERING =
  'The story was not saved: the guard is not answering. Start baori dev again, then press Save the story.'

/** A fetch that never reached the guard is a TypeError; say what to do, not the browser's words. */
const savingFailed = (error: unknown): string =>
  error instanceof TypeError ? NOT_ANSWERING : (error as Error).message

const offered = (state: ViewState): boolean =>
  state.replay &&
  state.runId !== undefined &&
  state.mode !== 'story' &&
  (state.run.mode ?? state.mode) === 'fakes' &&
  !calledModel(state.runs.find(({ id }) => id === state.runId))

/** Save the story, on a finished replay of a run on fakes; none in a story file or a live story. */
export function useSaveStory(
  state: ViewState,
  dispatch: Dispatch<ViewAction>,
): SaveStory | undefined {
  const [saving, setSaving] = useState(false)
  const save = useCallback(() => {
    setSaving(true)
    storyOf(state)
      .catch((error: unknown) => {
        dispatch({ type: 'notice', sentence: savingFailed(error) })
      })
      .finally(() => {
        setSaving(false)
      })
  }, [state, dispatch])
  return offered(state) ? { saving, save } : undefined
}
