import type { ReactElement } from 'react'

import type { ControlsModel } from '../../hooks/controls/use-controls.js'
import { moveName, movesFrom, offersRelease, type Move } from '../../state/controls/controls.js'

/** What opened a prompt: a move's button or the held runs button. */
export type Opener = Move | 'release'

/** The control buttons on screen, by what they open, so the focus goes back to one. */
export type Buttons = Map<Opener, HTMLButtonElement>

export interface ControlPartProps {
  readonly model: ControlsModel
  readonly buttons: Buttons
}

const keep = (buttons: Buttons, opener: Opener) => (node: HTMLButtonElement | null) => {
  if (node === null) buttons.delete(opener)
  else buttons.set(opener, node)
}

/** The moves allowed from the control in force, and the held runs button once there are held runs to release. */
export const ControlButtons = ({ model, buttons }: ControlPartProps): ReactElement => (
  <div className="control-buttons" data-control-buttons="yes">
    {movesFrom(model.read?.state.action).map((move) => (
      <button
        key={move}
        type="button"
        className={move === 'emergencyStop' ? 'quiet control-danger' : 'quiet'}
        data-control={move}
        disabled={model.busy !== undefined}
        ref={keep(buttons, move)}
        onClick={() => {
          model.press(move)
        }}
      >
        {model.busy === move ? 'Applying' : moveName(move)}
      </button>
    ))}
    {offersRelease(model.read) ? (
      <button
        type="button"
        className="quiet"
        data-control="release"
        disabled={model.busy !== undefined}
        ref={keep(buttons, 'release')}
        onClick={() => {
          model.openRelease(true)
        }}
      >
        Held runs
      </button>
    ) : null}
  </div>
)
