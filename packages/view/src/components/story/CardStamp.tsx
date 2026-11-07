import type { ReactElement } from 'react'

import { stampWords } from '../../state/story/stamps/answerer.js'

export interface CardStampProps {
  readonly text: string
}

export const CardStamp = ({ text }: CardStampProps): ReactElement => {
  const { head, rest } = stampWords(text)
  return (
    <p className="card-stamp" data-stamp={head}>
      <strong className="card-stamp-head">{head}</strong>
      {rest === '' ? null : <span className="card-stamp-rest">{rest}</span>}
    </p>
  )
}
