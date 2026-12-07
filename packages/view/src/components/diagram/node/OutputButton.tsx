import type { ReactElement } from 'react'

import { OUTPUT_ICON } from '../../../diagram/journey/step-icons.js'
import { OUTPUT } from '../../../diagram/plan-graph.js'
import { StepGlyph } from '../journey/StepGlyph.js'

export interface OutputButtonProps {
  readonly done: boolean
  readonly onOpen: (path: string) => void
  readonly plain?: boolean
  readonly ending?: 'filled' | 'stopped' | undefined
}

const wordOf = ({ done, plain = false, ending }: OutputButtonProps): string => {
  if (ending === 'stopped') return 'Stopped'
  if (plain) return 'Result'
  return done ? 'done' : 'not yet'
}

const classOf = ({ done, plain = false, ending }: OutputButtonProps): string =>
  ['end', 'end-output', done ? 'is-done' : '', plain ? 'well' : '', ending ? `is-${ending}` : '']
    .filter(Boolean)
    .join(' ')

export const OutputButton = (props: OutputButtonProps): ReactElement => (
  <button
    type="button"
    className={classOf(props)}
    data-step={OUTPUT}
    data-well={props.plain === true ? (props.ending ?? 'waiting') : undefined}
    onClick={() => {
      props.onOpen(OUTPUT)
    }}
  >
    {props.plain === true ? (
      <>
        <StepGlyph icon={OUTPUT_ICON} />
        <span className="well-ring" aria-hidden="true">
          <span className="well-water" data-well-water="yes" />
        </span>
      </>
    ) : null}
    <span className="end-word">{wordOf(props)}</span>
    <span className="end-label">{props.plain === true ? 'What changed' : 'output'}</span>
  </button>
)
