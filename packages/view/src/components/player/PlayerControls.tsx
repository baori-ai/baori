import type { ReactElement } from 'react'

import type { Presenter } from '../../hooks/story/use-presenter.js'
import type { SaveStory as Saving } from '../../hooks/story/use-save-story.js'
import type { PlayerModel } from '../../hooks/use-story.js'
import { Icon } from './Icon.js'
import { PlayerSpeeds } from './PlayerSpeeds.js'
import { PlayerSteps } from './PlayerSteps.js'
import { SaveStory } from './SaveStory.js'

export interface PlayerControlsProps {
  readonly player: PlayerModel
  readonly playing: boolean
  /** The decision's beat, or -1 when nobody is asked. */
  readonly decision: number
  readonly presenter: Presenter
  readonly save?: Saving | undefined
}

const PresenterButton = ({ presenter }: Pick<PlayerControlsProps, 'presenter'>): ReactElement => (
  <button
    type="button"
    className="player-word"
    data-presenter-button="yes"
    aria-pressed={presenter.on}
    onClick={presenter.toggle}
  >
    <Icon name="present" />
    Presenter mode
  </button>
)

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
      <PresenterButton presenter={presenter} />
      {props.save === undefined ? null : <SaveStory save={props.save} />}
    </div>
  )
}
