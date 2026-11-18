import type { ReactElement, RefObject } from 'react'

import { CardRefusal } from './card/CardRefusal.js'
import { ReconfirmPrompt } from './ReconfirmPrompt.js'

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
