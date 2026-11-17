import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { conditionOf, titleOf } from '../../diagram/words.js'
import type { Reel } from '../../hooks/use-story.js'
import { otherShows } from '../../state/answer.js'
import type { ApprovalState } from '../../state/run-state.js'
import { answererOf } from '../../state/story/stamps/answerer.js'
import { peopleWords } from '../../state/story/words.js'
import { AddresseeRows } from '../panel/card/AddresseeRows.js'
import { CardValues } from '../panel/card/CardValues.js'
import { HoldBar } from './HoldBar.js'

export interface ReplayCardProps {
  readonly approval: ApprovalState | undefined
  readonly step: Step | undefined
  readonly reel: Reel
  readonly index: number
  readonly deciding: boolean
}

export const ReplayCard = (props: ReplayCardProps): ReactElement => {
  const { approval, step, reel, index } = props
  const condition = step === undefined ? undefined : (conditionOf(step) ?? titleOf(step))
  return (
    <section className="card stage-replay-card" data-card="replay" aria-label="A person decides">
      <p className="card-eyebrow">A person decides · {peopleWords(approval?.approvers ?? [])}</p>
      {condition === undefined ? null : <h2 className="card-title">{condition}</h2>}
      {approval === undefined ? null : <AddresseeRows shows={approval.shows} />}
      {approval === undefined ? null : <CardValues values={otherShows(approval.shows)} />}
      {props.deciding ? (
        <HoldBar reel={reel} index={index} who={answererOf(reel.beats, index)} />
      ) : null}
    </section>
  )
}
