import { useId, useState, type ReactElement } from 'react'

import {
  answerWords,
  parseTry,
  tryAnswer,
  type TryIt as TryBox,
} from '../../state/policies/try-it.js'
import { Icon } from '../player/Icon.js'
import { TryField } from './TryField.js'

export interface TryItProps {
  readonly box: TryBox
}

/** Try it: a value typed or slid, and what the agent would do at it by the plan's own checks. */
export const TryIt = ({ box }: TryItProps): ReactElement => {
  const id = useId()
  const [text, setText] = useState(String(box.start))
  const value = parseTry(text)
  const answer = value === undefined ? undefined : answerWords(tryAnswer(box, value))
  return (
    <section className="page-box try-it" aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`}>
        <Icon name="search" className="policy-icon" />
        Try it: what would the agent do?
      </h3>
      <TryField id={id} box={box} text={text} value={value} onText={setText} />
      <div
        className="try-answer"
        role="status"
        aria-live="polite"
        data-answer={answer === undefined ? 'none' : 'shown'}
      >
        {answer === undefined ? null : (
          <>
            <b>{answer.head}</b>
            {answer.line === '' ? null : <small>{answer.line}</small>}
          </>
        )}
      </div>
    </section>
  )
}
