import type { ReactElement } from 'react'

import { answeredWhen } from '../../state/reconfirm/reconfirm.js'
import type { ApprovalState } from '../../state/run-state.js'
import { Fact } from './detail/Fact.js'

/** Who answered: the signed-in person and when, or the name typed in the answer, not verified. */
export const AnsweredBy = ({
  approval,
}: {
  readonly approval: ApprovalState
}): ReactElement | null => {
  const { by, person, answeredAt } = approval
  if (person === undefined)
    return by === undefined ? null : <Fact label="Named in the answer, not verified" value={by} />
  return (
    <>
      <Fact label="Answered by, signed in" value={`${by ?? ''} (${person})`} />
      {answeredAt === undefined ? null : (
        <Fact label="Answered at" value={answeredWhen(answeredAt)} />
      )}
    </>
  )
}
