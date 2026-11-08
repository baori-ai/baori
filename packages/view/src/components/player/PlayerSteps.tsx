import type { ReactElement } from 'react'

import type { PlayerModel } from '../../hooks/use-story.js'
import { Icon } from './Icon.js'

export interface PlayerStepsProps {
  readonly player: PlayerModel
  readonly playing: boolean
}

/** Play or pause; once the story has ended, Play tells it again from the start. */
const playOrPause = (player: PlayerModel): void => {
  if (player.toggle()) return
  player.to(0)
  player.toggle()
}

export const PlayerSteps = ({ player, playing }: PlayerStepsProps): ReactElement => (
  <div className="player-group">
    <button
      type="button"
      className="player-button"
      aria-label="Previous beat"
      onClick={() => {
        player.step(-1)
      }}
    >
      <Icon name="previous" />
    </button>
    <button
      type="button"
      className="player-button is-main"
      aria-label={playing ? 'Pause story' : 'Play story'}
      onClick={() => {
        playOrPause(player)
      }}
    >
      <Icon name={playing ? 'pause' : 'play'} />
    </button>
    <button
      type="button"
      className="player-button"
      aria-label="Next beat"
      onClick={() => {
        player.step(1)
      }}
    >
      <Icon name="next" />
    </button>
  </div>
)
