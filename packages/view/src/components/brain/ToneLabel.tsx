import type { ReactElement } from 'react'

import type { Tone } from '../../state/brain/board-state.js'

export interface ToneLabelProps {
  readonly tone: Tone
  readonly text: string
}

/** A status: the word always shows, the colour only helps. */
export const ToneLabel = ({ tone, text }: ToneLabelProps): ReactElement => (
  <span data-label={text} className={`brain-label brain-label-${tone}`}>
    {text}
  </span>
)
