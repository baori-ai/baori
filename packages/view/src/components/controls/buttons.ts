import type { ControlsModel } from '../../hooks/controls/use-controls.js'
import type { Move } from '../../state/controls/controls.js'

/** What opened a prompt: a move's button or the held runs button. */
export type Opener = Move | 'release'

/** The control buttons on screen, by what they open, so the focus goes back to one. */
export type Buttons = Map<Opener, HTMLButtonElement>

export interface ControlPartProps {
  readonly model: ControlsModel
  readonly buttons: Buttons
}

/** Keeps a button under what it opens while it is on screen. */
export const keep =
  (buttons: Buttons, opener: Opener) =>
  (node: HTMLButtonElement | null): void => {
    if (node === null) buttons.delete(opener)
    else buttons.set(opener, node)
  }
