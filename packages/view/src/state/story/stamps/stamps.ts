import type { Step } from '@baori/contract'

import { joined } from '../../plan-lookup.js'
import { refOf, type Value } from '../../reduce-approval.js'
import type { Beat, BeatKind } from '../beat-kind.js'
import {
  currencyOf,
  customIn,
  numberOf,
  planStep,
  stepState,
  textOf,
  valuesIn,
  type CaptionContext,
} from '../caption-context.js'
import { budgetAnswers } from '../../budget/captions.js'
import { moneyWords, personName } from '../words.js'
import {
  aiStamps,
  branchWord,
  fallbackWord,
  stamp,
  verdictWord,
  writeWord,
  type Stamp,
} from './stamp-words.js'

type StampMaker = (context: CaptionContext, beat: Beat) => readonly Stamp[]

const NONE: readonly Stamp[] = []

const branchesOf = (step: Step | undefined): readonly Step[] =>
  step !== undefined && 'steps' in step ? step.steps : []

const parallel: StampMaker = (context, beat) =>
  branchesOf(planStep(context, beat.focus)).flatMap((branch) => {
    const output = stepState(context, joined(beat.focus, branch.id))?.output
    const word = branchWord(output, currencyOf(context.run))
    return word === undefined ? [] : [stamp(word, 'plain')]
  })

const gate: StampMaker = (context, beat) => {
  if (stepState(context, beat.focus)?.status !== 'stopped') return NONE
  const to = textOf((planStep(context, beat.focus) as Value | undefined)?.otherwise, 'to')
  return to === undefined ? NONE : [stamp(`to ${to.replace(/-/g, ' ')}`, 'attention')]
}

const answerStamp = (context: CaptionContext, value: Value): Stamp => {
  const who = personName(textOf(value, 'by'))
  if (textOf(value, 'decision') === 'declined') return stamp(`declined by ${who}`, 'attention')
  const changed = numberOf(value.change, 'amount')
  const money = changed === undefined ? '' : `${moneyWords(changed, currencyOf(context.run))} · `
  return stamp(`approved · ${money}${who}`, 'attention')
}

const write: StampMaker = (context, beat) => {
  const state = stepState(context, beat.focus)
  if (state?.status !== 'done') return NONE
  const word = writeWord(planStep(context, beat.focus), state.output, currencyOf(context.run))
  return [stamp(word, 'water')]
}

const fallback: StampMaker = (context, beat) => {
  const path = refOf(customIn(context, beat, 'fallback.used'), 'fallback')?.path
  const backup = path === undefined ? undefined : planStep(context, path)
  return [stamp(fallbackWord(backup ?? planStep(context, beat.focus)?.orUse), 'attention')]
}

const notify: StampMaker = (context, beat) => {
  const sent = customIn(context, beat, 'notify.sent')
  const to = textOf(sent, 'to') ?? textOf(sent, 'channel')
  return to === undefined ? NONE : [stamp(`${to} told`, 'plain')]
}

const MAKERS: Readonly<Partial<Record<BeatKind, StampMaker>>> = {
  step: (context, beat) =>
    planStep(context, beat.focus)?.kind === 'ai' ? aiStamps(stepState(context, beat.focus)) : NONE,
  parallel,
  surface: (context, beat) => [
    verdictWord(
      planStep(context, beat.focus),
      (stepState(context, beat.focus)?.output as Value | undefined)?.ok,
    ),
  ],
  gate,
  answer: (context, beat) =>
    valuesIn(context, beat, 'approval.answered').map((value) => answerStamp(context, value)),
  expired: () => [stamp('no answer in time', 'attention')],
  raised: (context, beat) =>
    budgetAnswers(context, beat).map((answer) =>
      answer.stopped
        ? stamp(`stopped by ${personName(answer.by)}`, 'attention')
        : stamp(
            `limit raised to ${moneyWords(answer.new, context.run.budget?.currency)} · ${personName(answer.by)}`,
            'attention',
          ),
    ),
  write,
  fallback,
  notify,
}

/** The words a beat stamps on the ticket, from the stamps table; most beats stamp nothing. */
export const stampsOf = (context: CaptionContext, beat: Beat): readonly Stamp[] =>
  MAKERS[beat.kind]?.(context, beat) ?? NONE
