import type { ReactElement } from 'react'

import type { Presenter } from '../../hooks/story/use-presenter.js'
import { Icon } from './Icon.js'

export interface PresenterButtonProps {
  readonly presenter: Presenter
}

/** Turns presenter mode on and off, and says which it is. */
export const PresenterButton = ({ presenter }: PresenterButtonProps): ReactElement => (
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
