import type { ReactElement } from 'react'

import type { Presenter } from '../../hooks/story/use-presenter.js'
import type { PlayerModel } from '../../hooks/use-story.js'
import { Icon } from './Icon.js'
import { PlayerSpeeds } from './PlayerSpeeds.js'
import { PlayerSteps } from './PlayerSteps.js'

export interface PlayerControlsProps {
  readonly player: PlayerModel
  readonly playing: boolean
  /** The decision's beat, or -1 when nobody is asked. */
  readonly decision: number
  readonly presenter: Presenter
}

export const PlayerControls = (props: PlayerControlsProps): ReactElement => {
  const { player, decision, presenter } = props
  return (
    <div className="player-controls">
      <PlayerSteps player={player} playing={props.playing} />
      {decision < 0 ? null : (
        <button
          type="button"
          className="player-word"
          onClick={() => {
            player.to(decision)
          }}
        >
          Skip to the decision
        </button>
      )}
      <PlayerSpeeds player={player} />
      <button
        type="button"
        className="player-word"
        aria-pressed={player.settings.real}
        onClick={() => {
          player.real(!player.settings.real)
        }}
      >
        Real time
      </button>
      <button
        type="button"
        className="player-word"
        aria-pressed={presenter.on}
        onClick={presenter.toggle}
      >
        <Icon name="present" />
        Presenter mode
      </button>
    </div>
  )
}
