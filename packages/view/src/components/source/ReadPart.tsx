import type { ReactElement } from 'react'

import type { Sentences } from '../../diagram/explain.js'
import { NO_TITLE } from '../../diagram/words.js'
import { BOTH_AT_ONCE, type Part } from '../../state/parts/plan-parts.js'
import { stepCode } from '../../state/source/step-code.js'

export interface ReadPartProps {
  readonly part: Part
  readonly sentences: Sentences
}

/** One part of the plan: its numbered steps, each a plain sentence above its one technical line. */
export const ReadPart = ({ part, sentences }: ReadPartProps): ReactElement => {
  const id = `part-${String(part.number)}`
  return (
    <section className="read-part" aria-labelledby={id}>
      <h2 id={id}>
        <span className="part-number">{part.number}</span>
        {part.name}
      </h2>
      <ol aria-label={`Part ${String(part.number)}, ${part.name}`}>
        {part.slots.flatMap(({ kind, steps }) =>
          steps.map(({ number, path, step }) => (
            <li key={path} data-step={number}>
              <span className="step-number">{number}</span>
              <div>
                <p>{sentences.get(path) ?? NO_TITLE}</p>
                {kind === 'both' ? <small>{BOTH_AT_ONCE}</small> : null}
                <code data-code="step">{stepCode(step)}</code>
              </div>
            </li>
          )),
        )}
      </ol>
    </section>
  )
}
