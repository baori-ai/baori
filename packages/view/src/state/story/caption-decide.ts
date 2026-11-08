import type { Step } from '@baori/contract'

type ApprovalStep = Extract<Step, { readonly kind: 'approval' }>

import type { Value } from '../reduce-approval.js'
import type { RunState } from '../run-state.js'
import { moneyText } from '../selectors.js'
import {
  currencyOf,
  customIn,
  namedRead,
  nothingMoved,
  numberOf,
  planStep,
  runNameOf,
  textOf,
  valuesIn,
  type CaptionContext,
  type Template,
} from './caption-context.js'
import type { Beat } from './beat-kind.js'
import {
  capitalise,
  durationWords,
  moneyWords,
  numberText,
  peopleWords,
  personName,
  quoted,
  realDuration,
} from './words.js'

const OPS: Readonly<Record<string, string>> = {
  '>': 'over',
  '>=': 'at least',
  '<': 'under',
  '<=': 'at most',
}

const approvalAt = (context: CaptionContext, path: string): ApprovalStep | undefined => {
  const planned = planStep(context, path)
  return planned?.kind === 'approval' ? planned : undefined
}

const dig = (value: unknown, keys: readonly string[]): unknown =>
  keys.reduce<unknown>((held, key) => (held as Value | undefined)?.[key], value)

const readValue = (run: RunState, read: string): unknown => {
  const [head = '', ...rest] = read.split('.')
  if (head === 'input') return dig(run.input, rest)
  const path = run.order.find((known) => known === head || known.endsWith(`.${head}`))
  return path === undefined ? undefined : dig(run.steps[path]?.output, rest)
}

const valueText = (value: unknown): string =>
  typeof value === 'number' ? numberText(value) : String(value)

const stringsOf = (value: Value, key: string): readonly string[] | undefined => {
  const found = value[key]
  return Array.isArray(found) ? found.filter((item) => typeof item === 'string') : undefined
}

const askedOf = (
  context: CaptionContext,
  beat: Beat,
): { readonly people: string; readonly count: number } => {
  const approval = approvalAt(context, beat.focus)
  const asked = customIn(context, beat, 'approval.requested')
  return {
    people: peopleWords(stringsOf(asked, 'approvers') ?? approval?.approvers ?? []),
    count: numberOf(asked, 'count') ?? approval?.count ?? 1,
  }
}

export const decision: Template = (context, beat) => {
  const approval = approvalAt(context, beat.focus)
  const { people, count } = askedOf(context, beat)
  const within = durationWords(approval?.within)
  const check = approval?.condition?.check
  const span = within === '' ? '' : `, within ${within}`
  if (check === undefined) return `${capitalise(people)} must say yes${span}.`
  const value = valueText(readValue(context.run, check.read))
  const op = OPS[check.op] ?? check.op
  return `The ${namedRead(check.read)} is ${value}, ${op} ${valueText(check.value)}, so ${people} must say yes${count > 1 ? ', both of them' : ''}${span}.`
}

const answerLine = (context: CaptionContext, beat: Beat, value: Value): string => {
  const who = personName(textOf(value, 'by'))
  const comment = textOf(value, 'comment')
  const said = comment === undefined ? '' : ` ${quoted(comment)}`
  if (textOf(value, 'decision') === 'declined')
    return `${who} declined.${said} The ${runNameOf(context.plan)} stops here.`
  const changed = numberOf(value.change, 'amount')
  const currency = currencyOf(context.run)
  const proposed = context.run.approvals[beat.focus]?.proposed.amount
  const change =
    changed === undefined
      ? ''
      : ` with a change: ${moneyWords(changed, currency)} instead of ${moneyWords(proposed, currency)}`
  const received = numberOf(value, 'received') ?? 0
  const needed = numberOf(value, 'needed') ?? 0
  const more = received < needed ? ` That is ${String(received)} of ${String(needed)}.` : ''
  return `${who} approved${change}.${said}${more}`
}

export const answer: Template = (context, beat) =>
  valuesIn(context, beat, 'approval.answered')
    .map((value) => answerLine(context, beat, value))
    .join(' ')

export const expired: Template = (context, beat) => {
  const within = durationWords(approvalAt(context, beat.focus)?.within)
  return `Nobody answered ${within === '' ? 'in time' : `within ${within}`}, so the run stops safely. ${nothingMoved(context)}`
}

export const skipped: Template = (context, beat) => {
  const reason = textOf(customIn(context, beat, 'approval.skipped'), 'reason')
  const approvers = approvalAt(context, beat.focus)?.approvers ?? []
  const verb = approvers.length > 1 ? 'are' : 'is'
  return `Not needed: ${reason ?? 'the condition did not hold'}, so ${peopleWords(approvers)} ${verb} not asked.`
}

const approvedBy = (context: CaptionContext, beat: Beat): number =>
  new Set(
    valuesIn(context, { ...beat, from: 0 }, 'approval.answered')
      .filter((value) => textOf(value, 'decision') !== 'declined')
      .map((value) => personName(textOf(value, 'by'))),
  ).size

const completed = (context: CaptionContext, beat: Beat): string => {
  const result = context.run.output
  const amount = numberOf(result, 'amount')
  const refunded = (result as Value | undefined)?.refunded === true && amount !== undefined
  const what = refunded ? `Refunded ${moneyWords(amount, currencyOf(context.run))}` : 'Done'
  const count = approvedBy(context, beat)
  const people =
    count === 0
      ? 'No person was needed'
      : `${String(count)} ${count === 1 ? 'person' : 'people'} approved`
  return `${what}. ${people}.`
}

const WHERE: Readonly<Record<string, string>> = { approval: 'approval', gate: 'check' }

const stopped = (context: CaptionContext): string => {
  const by = context.run.stoppedBy
  const kind = by === undefined ? undefined : planStep(context, by)?.kind
  const where = kind === undefined ? '' : ` at the ${WHERE[kind] ?? 'step'}`
  const held = by === undefined ? undefined : context.run.steps[by]
  const reason = held?.error ?? held?.sentence
  return `Stopped${where}${reason === undefined ? '' : `: ${reason}`}. Nothing was changed.`
}

export const finish: Template = (context, beat) => {
  const { run } = context
  const money = (run.cost as Value | undefined)?.money
  const amount = numberOf(money, 'amount')
  const cost =
    amount === undefined
      ? 'No cost recorded'
      : `Cost ${moneyText(amount, textOf(money, 'currency'))}`
  const said = run.status === 'completed' ? completed(context, beat) : stopped(context)
  return `${said} ${cost}, and the real run took ${realDuration(run.durationMs)}.`
}
