import { useEffect, useRef, type ReactElement } from 'react'

export interface NeedsOutcomeProps {
  readonly sentence: string
  /** Next question, when another question waits. */
  readonly onNext: (() => void) | undefined
}

/** After an answer: what happened, a way to watch it, and the next question; focus lands on the outcome line. */
export const NeedsOutcome = ({ sentence, onNext }: NeedsOutcomeProps): ReactElement => {
  const line = useRef<HTMLParagraphElement>(null)
  useEffect(() => {
    line.current?.focus()
  }, [sentence])
  return (
    <div className="needs-outcome" data-needs-outcome="yes">
      <p ref={line} tabIndex={-1} role="status">
        {sentence}
      </p>
      <div className="needs-moves">
        <a className="action" href="#living-view">
          Watch it in the living view
        </a>
        {onNext === undefined ? null : (
          <button type="button" className="action primary" onClick={onNext}>
            Next question
          </button>
        )}
      </div>
    </div>
  )
}
