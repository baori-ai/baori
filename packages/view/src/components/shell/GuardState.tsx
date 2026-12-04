import type { ReactElement } from 'react'

import type { Controls } from '@baori/contract'

import { guardStateWords } from '../../state/controls/controls.js'
import { Icon } from '../player/Icon.js'

export interface GuardStateProps {
  readonly read: Controls | undefined
}

/** The sidebar's footer line: the guard state in plain words, linking to Controls. */
export const GuardState = ({ read }: GuardStateProps): ReactElement => {
  const state = guardStateWords(read)
  return (
    <a className="guard-state" href="#controls" data-guard-state={state.action}>
      <Icon name={state.icon} className="nav-icon" />
      <span>{state.words}</span>
    </a>
  )
}
