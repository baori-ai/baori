import type { ReactElement } from 'react'

import { announcement, stoppedSentence } from '../state/selectors.js'
import type { ViewState } from '../state/view-state.js'
import { Notice } from './Notice.js'

export interface NoticesProps {
  readonly state: ViewState
}

const NEXT_PLAN = 'A new plan is ready for the next run; this run keeps the plan it started on.'
const GUARD_GONE =
  'The guard is not answering, so the last state stays on screen. It comes back by itself.'
const STREAM_GONE = 'The stream of this run dropped, so the clock stopped. Trying again.'
const REMOTE = 'Anyone who can reach this page can answer an approval.'

/** That this is an AI agent, on the first run of a conversation only. */
const Disclosure = ({ sentence }: { sentence: string | undefined }): ReactElement | null =>
  sentence === undefined ? null : <Notice tone="info" text={sentence} />

/** The notices, and the run-state announcement, which stays quiet while a replay's caption speaks. */
export const Notices = ({ state }: NoticesProps): ReactElement => {
  const sentence = stoppedSentence(state.run)
  const unknown = state.run.unknown[0]
  return (
    <>
      {state.allowRemote ? <Notice tone="danger" text={REMOTE} /> : null}
      {state.replay ? (
        <p className="sr-only" data-notice="replay">
          Replay of a stored run: it plays from what was saved and spends no tokens. Play a new
          sample starts a fresh run.
        </p>
      ) : null}
      <Disclosure sentence={state.run.disclosure} />
      {state.guardGone ? <Notice tone="attention" text={GUARD_GONE} /> : null}
      {state.streamGone ? <Notice tone="attention" text={STREAM_GONE} /> : null}
      {state.nextPlanReady ? <Notice tone="info" text={NEXT_PLAN} /> : null}
      {state.notice === undefined ? null : <Notice tone="attention" text={state.notice} />}
      {sentence === undefined ? null : (
        <Notice tone="attention" text={`${state.run.status}: ${sentence}`} />
      )}
      {unknown === undefined ? null : (
        <Notice
          tone="attention"
          text={`This run sent an event this view does not know: ${unknown}.`}
        />
      )}
      <p className="sr-only" aria-live="polite" data-live="yes">
        {state.replay ? '' : announcement(state.run)}
      </p>
    </>
  )
}
