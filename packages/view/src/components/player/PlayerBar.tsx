import type { ReactElement } from 'react'

import type { Presenter } from '../../hooks/story/use-presenter.js'
import type { SaveStory } from '../../hooks/story/use-save-story.js'
import type { PlayerModel, Reel, Shown } from '../../hooks/use-story.js'
import { decisionAt } from '../../state/story/player/segments.js'
import { PlayerControls } from './PlayerControls.js'
import { Timeline } from './Timeline.js'

export interface PlayerBarProps {
  readonly reel: Reel
  readonly player: PlayerModel
  readonly shown: Shown
  readonly presenter: Presenter
  readonly save?: SaveStory | undefined
}

/** A replay's player: the timeline on its own full-width row, the controls under it. */
export const PlayerBar = ({
  reel,
  player,
  shown,
  presenter,
  save,
}: PlayerBarProps): ReactElement => (
  <section className="player" aria-label="Story player">
    <Timeline reel={reel} player={player} index={shown.index ?? 0} />
    <PlayerControls
      player={player}
      playing={shown.playing === true}
      decision={decisionAt(reel.beats)}
      presenter={presenter}
      save={save}
    />
  </section>
)
