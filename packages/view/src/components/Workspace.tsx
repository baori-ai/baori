import type { Dispatch, ReactElement } from 'react'

import { realClock } from '../data/clock.js'
import { nextPath } from '../diagram/journey/next-step.js'
import type { AppModel } from '../hooks/use-app.js'
import { canPlay, isEmptyState, type ViewAction } from '../state/reduce-view.js'
import { EmptyState } from './EmptyState.js'
import { Header } from './Header.js'
import { Notices } from './Notices.js'
import { Stage } from './Stage.js'

export interface WorkspaceProps {
  readonly model: AppModel
}

const opener =
  (dispatch: Dispatch<ViewAction>) =>
  (path: string): void => {
    dispatch({ type: 'panel', path, focus: true })
  }

const expander =
  (dispatch: Dispatch<ViewAction>) =>
  (path: string): void => {
    dispatch({ type: 'expand', path })
  }

const nextOf = ({ spot, plan, state }: AppModel): string | undefined =>
  spot === undefined || plan === undefined ? undefined : nextPath(plan, state.run)

export const Workspace = ({ model }: WorkspaceProps): ReactElement => {
  const { state, dispatch, plan, graph, play, sentences, caption, spot } = model
  const empty = isEmptyState(state)
  return (
    <main className="main">
      <Header
        state={state}
        clock={realClock}
        showPlay={!empty}
        playing={canPlay(state)}
        onPlay={play}
        onExplain={() => {
          dispatch({ type: 'explain' })
        }}
        plan={plan}
      />
      {empty ? <EmptyState onPlay={play} /> : null}
      <Notices state={state} />
      {graph === undefined ? null : (
        <Stage
          graph={graph}
          run={state.run}
          live={!state.streamGone && !state.guardGone}
          onOpen={opener(dispatch)}
          onExpand={expander(dispatch)}
          panel={state.panel}
          sentences={sentences}
          spot={spot}
          next={nextOf(model)}
          reel={model.reel}
        />
      )}
      <p className="caption" aria-live="polite" data-caption="yes">
        {caption}
      </p>
    </main>
  )
}
