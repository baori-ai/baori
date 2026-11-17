import { useEffect, useId, useRef, useState, type ReactElement, type RefObject } from 'react'

import {
  askedPhase,
  offersSignIn,
  RECONFIRM_WORDS,
  returnedFrom,
  signInAddress,
  withoutReturned,
  type Phase,
  type Returned,
} from '../../state/reconfirm/reconfirm.js'
import { CardRefusal } from './card/CardRefusal.js'

export interface ReconfirmPromptProps {
  /** Where to sign in again, once the guard refused a high-risk answer for want of a fresh sign-in. */
  readonly signIn: string | undefined
  readonly runId: string | undefined
  /** Gives focus back to the card. */
  readonly onBack: () => void
}

const ANNOUNCED: ReadonlySet<Phase> = new Set(['asked', 'expired', 'failed'])

/** How a fresh sign-in the address names ended, read once, and the address made clean of it. */
const useReturned = (): Returned | undefined => {
  const [returned] = useState(() => returnedFrom(globalThis.location.search))
  useEffect(() => {
    if (returned === undefined) return
    const { pathname, search, hash } = globalThis.location
    globalThis.history.replaceState(null, '', `${pathname}${withoutReturned(search)}${hash}`)
  }, [returned])
  return returned
}

/** The phase the prompt shows: the person's own choice for this refusal, else what the refusal or return says. */
const usePhase = (
  signIn: string | undefined,
): readonly [Phase | undefined, (phase: Phase) => void] => {
  const returned = useReturned()
  const [chosen, setChosen] = useState<Phase | undefined>(undefined)
  const [seen, setSeen] = useState(signIn)
  if (seen !== signIn) {
    setSeen(signIn)
    setChosen(undefined)
  }
  const shown = signIn === undefined ? returned : askedPhase(returned)
  return [chosen ?? shown, setChosen]
}

interface ButtonsProps {
  readonly phase: Phase
  readonly onSignIn: () => void
  readonly onCancel: () => void
}

const PromptButtons = ({ phase, onSignIn, onCancel }: ButtonsProps): ReactElement => (
  <div className="card-buttons">
    {offersSignIn(phase) ? (
      <button type="button" className="fresh" onClick={onSignIn}>
        Sign in again
      </button>
    ) : null}
    {phase === 'asked' || phase === 'expired' ? (
      <button type="button" className="fresh" onClick={onCancel}>
        Not now
      </button>
    ) : null}
  </div>
)

/** The re-confirmation of a high-risk answer: asks for a fresh sign-in, waits for it, and says how it ended. */
export const ReconfirmPrompt = ({
  signIn,
  runId,
  onBack,
}: ReconfirmPromptProps): ReactElement | null => {
  const [phase, choose] = usePhase(signIn)
  const title = useRef<HTMLHeadingElement>(null)
  const titleId = useId()
  useEffect(() => {
    if (phase !== undefined && phase !== 'cancelled' && phase !== 'waiting') title.current?.focus()
  }, [phase])
  if (phase === undefined) return null
  return (
    <section className="reconfirm" aria-labelledby={titleId} data-reconfirm={phase}>
      <h3 className="reconfirm-title" id={titleId} ref={title} tabIndex={-1}>
        Sign in again to answer
      </h3>
      <p className="said" role={ANNOUNCED.has(phase) ? 'alert' : 'status'}>
        {RECONFIRM_WORDS[phase]}
      </p>
      <PromptButtons
        phase={phase}
        onSignIn={() => {
          choose('waiting')
          globalThis.location.assign(signInAddress(signIn, runId))
        }}
        onCancel={() => {
          choose('cancelled')
          onBack()
        }}
      />
    </section>
  )
}

export interface CardSaidProps {
  readonly refused: string | undefined
  readonly signIn: string | undefined
  readonly runId: string | undefined
  readonly card: RefObject<HTMLElement | null>
  readonly onFreshRead: () => void
}

/** What a card says after its answer: the prompt for a fresh sign-in, or the guard's other refusal. */
export const CardSaid = ({
  refused,
  signIn,
  runId,
  card,
  onFreshRead,
}: CardSaidProps): ReactElement => (
  <>
    <ReconfirmPrompt
      signIn={signIn}
      runId={runId}
      onBack={() => {
        card.current?.querySelector<HTMLElement>('.card-title')?.focus()
      }}
    />
    {refused === undefined || signIn !== undefined ? null : (
      <CardRefusal refused={refused} onFreshRead={onFreshRead} />
    )}
  </>
)
