import type { ReactElement } from 'react'

import type { PlayerModel } from '../../hooks/use-story.js'
import type { Speed } from '../../state/story/story-clock.js'

/** The three speeds, shared by the player bar and Settings. */
export const SPEEDS: readonly {
  readonly speed: Speed
  readonly word: string
  readonly name: string
}[] = [
  { speed: 0.5, word: '½×', name: 'Half speed' },
  { speed: 1, word: '1×', name: 'Normal speed' },
  { speed: 2, word: '2×', name: 'Double speed' },
]

export const PlayerSpeeds = ({ player }: { readonly player: PlayerModel }): ReactElement => (
  <div className="player-group" role="group" aria-label="Speed">
    {SPEEDS.map(({ speed, word, name }) => (
      <button
        key={speed}
        type="button"
        className="player-speed"
        aria-pressed={player.settings.speed === speed}
        onClick={() => {
          player.speed(speed)
        }}
      >
        <span aria-hidden="true">{word}</span>
        <span className="sr-only">{name}</span>
      </button>
    ))}
  </div>
)
