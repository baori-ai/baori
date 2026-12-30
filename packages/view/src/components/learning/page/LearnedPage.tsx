import { useState, type ReactElement } from 'react'

import { guardLearning } from '../../../data/learning/learning-api.js'
import { useLearned } from '../../../hooks/learning/use-learned.js'
import { LEARNED_WORDS, lessonGroups } from '../../../state/learning/learned.js'
import { LearnedStatus } from '../LearnedStatus.js'
import { CorrectRecord } from '../correct/CorrectRecord.js'
import { LessonGroup } from './LessonGroup.js'
import { WaitingBanner } from './WaitingBanner.js'

const learning = guardLearning()

/** Opens a lesson, or closes it when it is the one open. */
const LEDE =
  'Lessons your agents use, in plain words. A person approves each one, and you can switch any of them off.'

const toggled =
  (id: string) =>
  (was: string | undefined): string | undefined =>
    was === id ? undefined : id

export interface LearnedPageProps {
  /** How many lesson approvals wait in Needs you. */
  readonly waiting: number
}

/** What Momo learned: the lessons in use and switched off, a switch each, and a lesson's details on click. */
export const LearnedPage = ({ waiting }: LearnedPageProps): ReactElement => {
  const learned = useLearned(learning)
  const [open, setOpen] = useState<string | undefined>(undefined)
  const { inUse, off } = lessonGroups(learned.state.rows)
  const { status, cursor, said } = learned.state
  const onOpen = (id: string): void => {
    setOpen(toggled(id))
  }
  return (
    <main className="page learned-page" data-page="learned">
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="learned">
          {LEARNED_WORDS.title}
        </h1>
        <p className="lede">{LEDE}</p>
      </header>
      {waiting > 0 ? <WaitingBanner count={waiting} /> : null}
      <p className="sr-only" role="status" aria-live="polite" data-said="learned">
        {said}
      </p>
      <LessonGroup
        title={LEARNED_WORDS.inUse}
        rows={inUse}
        learned={learned}
        open={open}
        onOpen={onOpen}
      />
      <LessonGroup
        title={LEARNED_WORDS.switchedOff}
        rows={off}
        learned={learned}
        open={open}
        onOpen={onOpen}
      />
      <LearnedStatus status={status} more={cursor !== ''} onMore={learned.more} />
      <CorrectRecord />
    </main>
  )
}
