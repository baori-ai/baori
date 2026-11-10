import { answerOf, landedWords, parkOf, reachedWords, type BudgetAnswer } from './park.js'
import { customOf } from '../story/beats.js'
import { eventsOf, type CaptionContext, type Template } from '../story/caption-context.js'
import type { Beat } from '../story/beat-kind.js'

/** The answers a person gave in a beat: each raise, and a stop that names who stopped the run. */
export const budgetAnswers = (context: CaptionContext, beat: Beat): readonly BudgetAnswer[] =>
  eventsOf(context, beat).flatMap((event) => {
    const raised = customOf(event, 'budget.raised')
    const stopped = customOf(event, 'budget.stopped')
    const found =
      raised === undefined
        ? stopped === undefined
          ? undefined
          : answerOf(stopped, true)
        : answerOf(raised, false)
    return found === undefined ? [] : [found]
  })

const parkIn = (context: CaptionContext, beat: Beat) => {
  const value = eventsOf(context, { ...beat, from: 0 })
    .map((event) => customOf(event, 'run.parked'))
    .filter((found) => found?.reason === 'budget')
    .at(-1)
  return parkOf(value ?? {})
}

export const budget: Template = (context, beat) =>
  `${reachedWords(parkIn(context, beat))} The run waits for a person to raise the limit or stop it.`

export const raised: Template = (context, beat) => {
  const park = parkIn(context, beat)
  return budgetAnswers(context, beat)
    .map((answer) => landedWords(park, answer))
    .join(' ')
}
