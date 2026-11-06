import type { ReactElement } from 'react'

import { realClock } from '../data/clock.js'
import type { AppModel } from '../hooks/use-app.js'
import { canPlay, isEmptyState } from '../state/reduce-view.js'
import { announcement } from '../state/selectors.js'
import { defined } from './defined.js'
import { EmptyState } from './EmptyState.js'
import { Header } from './Header.js'
import { Notices } from './Notices.js'
import { Stage } from './Stage.js'

export interface WorkspaceProps {
  readonly model: AppModel
}

export const Workspace = ({ model }: WorkspaceProps): ReactElement => {
  const { state, dispatch, plan, graph, play, sentences } = model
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
        {...(plan === undefined ? {} : { plan })}
      />
      {empty ? <EmptyState onPlay={play} /> : null}
      <Notices state={state} />
      <p className="sr-only" aria-live="polite" data-live="yes">
        {announcement(state.run)}
      </p>
      {graph === undefined ? null : (
        <Stage
          graph={graph}
          run={state.run}
          live={!state.streamGone && !state.guardGone}
          onOpen={(path) => {
            dispatch({ type: 'panel', path, focus: true })
          }}
          onExpand={(path) => {
            dispatch({ type: 'expand', path })
          }}
          {...defined('panel', state.panel)}
          {...defined('sentences', sentences)}
        />
      )}
    </main>
  )
}
