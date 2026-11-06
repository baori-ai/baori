import type { Plan } from '@baori/contract'
import type { ReactElement } from 'react'

import type { Clock } from '../data/clock.js'
import { fakesBadge } from '../state/reduce-view.js'
import type { ViewState } from '../state/view-state.js'
import { FakesBadge } from './FakesBadge.js'
import { Meters } from './Meters.js'

export interface HeaderProps {
  readonly state: ViewState
  readonly plan?: Plan
  readonly clock: Clock
  readonly showPlay: boolean
  readonly playing: boolean
  readonly onPlay: () => void
  readonly onExplain: () => void
}

export const Header = (props: HeaderProps): ReactElement => {
  const { state, plan, clock, showPlay, playing, onPlay, onExplain } = props
  return (
    <header className="header">
      <div>
        <h1 className="title">{plan?.title ?? state.agent ?? 'Baori'}</h1>
        {plan?.module === undefined ? null : <span className="header-module">{plan.module}</span>}
      </div>
      {fakesBadge(state) ? <FakesBadge /> : null}
      <span className="header-gap" />
      <button type="button" className="quiet" aria-pressed={state.explain} onClick={onExplain}>
        Explain
      </button>
      <Meters state={state} clock={clock} {...(plan === undefined ? {} : { plan })} />
      {showPlay ? (
        <button type="button" className="play" disabled={!playing} onClick={onPlay}>
          Play
        </button>
      ) : null}
    </header>
  )
}
