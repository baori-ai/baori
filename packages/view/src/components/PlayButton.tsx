import type { ReactElement } from 'react'

import type { ViewState } from '../state/view-state.js'

export interface PlayButtonProps {
  readonly state: ViewState
  readonly playing: boolean
  readonly onPlay: () => void
}

/** The title bar's Play; in a replay it says it starts a new sample, since the replay itself spends nothing. */
export const PlayButton = ({ state, playing, onPlay }: PlayButtonProps): ReactElement => (
  <button type="button" className="play" disabled={!playing} onClick={onPlay}>
    {state.replay ? 'Play a new sample' : 'Play'}
  </button>
)
