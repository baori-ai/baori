import type { ReactElement, ReactNode } from 'react'
import type { Plan } from '@baori/contract'

import type { Clock } from '../data/clock.js'
import { fakesBadge } from '../state/reduce-view.js'
import type { ViewState } from '../state/view-state.js'
import { DraftHeader } from './draft/DraftHeader.js'
import { FakesBadge } from './FakesBadge.js'
import { Meters } from './Meters.js'
import type { Technical } from '../hooks/story/use-technical.js'

export interface HeaderProps {
  readonly state: ViewState
  readonly plan?: Plan | undefined
  readonly clock: Clock
  readonly showPlay: boolean
  readonly playing: boolean
  readonly onPlay: () => void
  readonly onExplain: () => void
  readonly technical: Technical
  /** The compact agent and run choice in the title bar. */
  readonly picker?: ReactNode
  /** A story is told, so the right rail and the player say the step and the time, and the title bar stays calm. */
  readonly story?: boolean
}

/** The one quiet mode pill: a replay spends nothing, else the fakes or live models badge. */
const modePill = (state: ViewState): ReactNode => {
  if (state.replay) {
    return (
      <span className="pill pill-quiet" data-badge="replay">
        Replay · no tokens spent
      </span>
    )
  }
  return fakesBadge(state) || liveModels(state) ? (
    <FakesBadge live={liveModels(state)} reach={state.reach} />
  ) : null
}

/** Whether the guard calls real models: the badge then gives the live statement. */
export const liveModels = (state: ViewState): boolean => state.models === 'live'

/** The title bar's Play; in a replay it says it starts a new sample, since the replay itself spends nothing. */
const PlayButton = ({
  state,
  playing,
  onPlay,
}: Pick<HeaderProps, 'state' | 'playing' | 'onPlay'>): ReactElement => (
  <button type="button" className="play" disabled={!playing} onClick={onPlay}>
    {state.replay ? 'Play a new sample' : 'Play'}
  </button>
)

export const Header = (props: HeaderProps): ReactElement => {
  const { state, plan, clock, showPlay, onExplain, technical, picker } = props
  const calm = props.story === true && !technical.on
  return (
    <header className="header" data-header="yes">
      <div>
        <h1 className="title" tabIndex={-1} data-page-title="living-view">
          {plan?.title ?? state.agent ?? 'Baori'}
        </h1>
        {plan?.module === undefined || calm ? null : (
          <span className="header-module">{plan.module}</span>
        )}
      </div>
      {modePill(state)}
      {picker}
      <DraftHeader />
      <span className="header-gap" />
      <button type="button" className="quiet" aria-pressed={state.explain} onClick={onExplain}>
        Explain
      </button>
      <button
        type="button"
        className="quiet"
        aria-pressed={technical.on}
        data-switch="technical"
        onClick={technical.toggle}
      >
        Technical
      </button>
      {calm ? null : <Meters state={state} clock={clock} plan={plan} />}
      {showPlay ? <PlayButton state={state} playing={props.playing} onPlay={props.onPlay} /> : null}
    </header>
  )
}
