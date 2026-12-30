import { useMemo, type Dispatch, type ReactElement, type ReactNode } from 'react'

import { realClock } from '../data/clock.js'
import { nextPath } from '../diagram/journey/next-step.js'
import type { ControlsModel } from '../hooks/controls/use-controls.js'
import type { AppModel } from '../hooks/use-app.js'
import { planParts, type Part } from '../state/parts/plan-parts.js'
import { canPlay, isEmptyState, type ViewAction } from '../state/reduce-view.js'
import { EmptyState } from './EmptyState.js'
import { DraftContext } from '../hooks/draft/use-draft.js'
import { Header } from './Header.js'
import { RunPicker } from './shell/RunPicker.js'
import { Notices } from './Notices.js'
import { Controls } from './controls/Controls.js'
import { PlayerBar } from './player/PlayerBar.js'
import { Shelves } from './diagram/shelves/Shelves.js'
import { Stage } from './Stage.js'
import { StageApproval } from './story/StageApproval.js'
import { FRAMES, StageFrame } from './story/StageFrame.js'
import { StoryHud } from './story/StoryHud.js'
import { StepRail } from './story/StepRail.js'
import { stepRail } from '../diagram/journey/step-rail.js'
import { StoryReceipt } from './story/StoryReceipt.js'

export interface WorkspaceProps {
  readonly model: AppModel
  readonly controls: ControlsModel
  /** The view shown alone, where the title bar picker names Baori. */
  readonly named?: boolean | undefined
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

/** The right column of a story: the step the story is on, or the plan's parts while it shows the whole plan. */
const railOf = (model: AppModel, parts: readonly Part[] | undefined): ReactNode => {
  const { spot, reel, technical, state } = model
  if (technical.on || spot === undefined || reel === undefined || parts === undefined) return null
  return <StepRail rail={stepRail(parts, spot.focus, state.run)} parts={parts} />
}

const overlaysOf = (model: AppModel): ReactNode => {
  const { spot, reel, technical, state } = model
  if (technical.on || spot === undefined || reel === undefined) return null
  if (FRAMES.has(spot.kind)) return <StageFrame model={model} />
  return (
    <>
      <StoryHud reel={reel} run={state.run} speed={model.story.speed ?? 1} />
      <StageApproval model={model} />
      {spot.kind === 'finish' ? (
        <div className="stage-card stage-receipt" data-receipt-card="yes">
          <StoryReceipt receipt={reel.receipt} ticket={reel.ticket} />
        </div>
      ) : null}
    </>
  )
}

/** A stored run has the player in both views; a live story has none. */
const playerOf = ({ story, presenter, save }: AppModel): ReactNode =>
  story.reel === undefined || story.player === undefined ? null : (
    <PlayerBar
      reel={story.reel}
      player={story.player}
      shown={story}
      presenter={presenter}
      save={save}
    />
  )

/** A stored story on the big screen is only watched: its picture takes no focus, so Tab stays in the player. */
const watchedOnly = ({ presenter, story }: AppModel): boolean =>
  presenter.on && story.player !== undefined

const stageOf = (model: AppModel, parts: readonly Part[] | undefined): ReactNode => {
  const { state, dispatch, graph, sentences, spot } = model
  if (graph === undefined) return null
  const rail = railOf(model, parts)
  const still = watchedOnly(model)
  return (
    <div className={rail === null ? 'stage-wrap' : 'stage-wrap has-rail'}>
      <div className="stage-room">
        <div className="stage-picture" inert={still}>
          <Stage
            graph={graph}
            run={state.run}
            live={!state.streamGone && !state.guardGone}
            onOpen={opener(dispatch)}
            onExpand={expander(dispatch)}
            panel={state.panel}
            sentences={sentences}
            spot={model.technical.on ? undefined : spot}
            next={nextOf(model)}
            reel={model.reel}
            playing={model.story.playing}
            parts={parts}
          />
          {state.panel === undefined ? (
            <Shelves
              run={state.run}
              rehearsal={model.reel !== undefined || state.run.mode !== 'live'}
            />
          ) : null}
        </div>
        {overlaysOf(model)}
      </div>
      {rail === null ? null : (
        <div className="stage-picture" inert={still}>
          {rail}
        </div>
      )}
    </div>
  )
}

export const Workspace = ({ model, controls, named = false }: WorkspaceProps): ReactElement => {
  const { state, dispatch, plan, play, caption } = model
  const empty = isEmptyState(state)
  const parts = useMemo(() => (plan === undefined ? undefined : planParts(plan)), [plan])
  return (
    <DraftContext.Provider value={model.draft}>
      <main className="main">
        <Header
          state={state}
          clock={realClock}
          showPlay={!empty && state.mode !== 'story'}
          playing={canPlay(state)}
          onPlay={play}
          onExplain={() => {
            dispatch({ type: 'explain' })
          }}
          technical={model.technical}
          plan={plan}
          picker={<RunPicker model={model} named={named} />}
          story={state.replay || state.mode === 'story'}
        />
        {model.presenter.on ? <h1 className="sr-only">{plan?.title ?? 'Baori'}</h1> : null}
        {empty ? <EmptyState onPlay={play} /> : null}
        <Notices state={state} />
        {state.replay || state.mode === 'story' ? null : <Controls model={controls} />}
        {stageOf(model, parts)}
        <p className="caption" aria-live="polite" data-caption="yes">
          {caption}
        </p>
        {playerOf(model)}
      </main>
    </DraftContext.Provider>
  )
}
