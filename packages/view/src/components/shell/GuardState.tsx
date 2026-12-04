import type { ReactElement } from 'react'

import type { Controls } from '@baori/contract'

import { guardStateWords } from '../../state/controls/controls.js'

export interface GuardStateProps {
  readonly read: Controls | undefined
}

/** The sidebar's footer line: a dot and the guard state in plain words, in its state colour, linking to Controls. */
export const GuardState = ({ read }: GuardStateProps): ReactElement => {
  const state = guardStateWords(read)
  return (
    <a className="guard-state" href="#controls" data-guard-state={state.action}>
      <span className="guard-dot" aria-hidden="true" />
      <span>{state.words}</span>
    </a>
  )
}
