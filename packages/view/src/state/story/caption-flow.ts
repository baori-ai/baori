import type { Step } from '@baori/contract'

import { joined } from '../plan-lookup.js'
import { refOf, type Value } from '../reduce-approval.js'
import type { StepState } from '../run-state.js'
import {
  around,
  cleanTitle,
  customIn,
  hintsFor,
  nounOf,
  numberOf,
  okSaid,
  planStep,
  stepState,
  textOf,
  titleAt,
  type Template,
} from './caption-context.js'
import { summarise } from './summary.js'
import { capitalise, cutNear, durationWords, lowerFirst, quoted, roleWords } from './words.js'

const article = (noun: string): string => (/^[aeiou]/i.test(noun) ? `an ${noun}` : `a ${noun}`)

const only = (parts: readonly (string | undefined)[]): string =>
  parts.filter((part) => part !== undefined && part !== '').join('')

export const enter: Template = ({ run, plan }) => {
  const noun = nounOf(plan)
  const subject = textOf(run.input, 'subject')
  const body = textOf(run.input, 'body')
  return only([
    `${capitalise(article(noun))} arrives: ${subject === undefined ? article(noun) : quoted(subject)}.`,
    body === undefined ? undefined : ` It says: ${quoted(cutNear(body, 80))}`,
  ])
}

const untrustedLine = (noun: string): string =>
  ` The ${noun}’s own words are marked untrusted from here on.`

const aiAnswer = (title: string, state: StepState | undefined, noun: string): string => {
  const output = state?.output
  if (typeof output !== 'string' || output.length >= 24)
    return `${title}: AI writes ${summarise(output)}`
  return only([
    `${title}: AI reads it and answers ${quoted(output)}.`,
    state?.untrusted === true ? untrustedLine(noun) : '',
  ])
}

export const step: Template = (context, beat) => {
  const planned = planStep(context, beat.focus)
  const state = stepState(context, beat.focus)
  const title = titleAt(context, beat.focus)
  if (planned?.kind === 'ai') return aiAnswer(title, state, nounOf(context.plan))
  if (state?.status === 'failed') return `${title} failed: ${state.error ?? 'no reason given'}.`
  const said = summarise(state?.output, hintsFor(context, planned))
  return `${title}: ${said === '' ? 'done' : said}.`
}

const gateStopped = (state: StepState | undefined): boolean =>
  state?.status === 'stopped' || (state?.output as Value | undefined)?.passed === false

export const gate: Template = (context, beat) => {
  const planned = planStep(context, beat.focus)
  const label = planned?.condition?.label ?? titleAt(context, beat.focus)
  const question = label.replace(/^(unless|when)\s+/, '')
  const handover = planned?.otherwise?.to
  const to = handover === undefined ? undefined : roleWords(handover)
  if (gateStopped(stepState(context, beat.focus))) {
    return `Check that ${question}: no. The run stops here${around(to, (who) => ` and hands it to ${who}`)}.`
  }
  return `Check that ${question}: yes, so it carries on.${around(to, (who) => ` If not, it would go to ${who}.`)}`
}

export const parallel: Template = (context, beat) => {
  const planned = planStep(context, beat.focus)
  const branches = planned !== undefined && 'steps' in planned ? planned.steps : []
  const said = branches
    .map((branch) =>
      summarise(
        stepState(context, joined(beat.focus, branch.id))?.output,
        hintsFor(context, branch),
      ),
    )
    .filter((part) => part !== '')
  return `${titleAt(context, beat.focus)}, at the same time: ${said.join('; ')}.`
}

export const innerPlan = (
  step: Step | undefined,
): { readonly title: string; readonly steps: readonly Step[] } =>
  step?.kind === 'agent'
    ? { title: step.plan.title ?? step.agent, steps: step.plan.steps }
    : { title: 'sub-agent', steps: [] }

export const dive: Template = (context, beat) => {
  const inner = innerPlan(planStep(context, beat.focus))
  const count = inner.steps.length
  return `${titleAt(context, beat.focus)}: a small agent of its own, ${quoted(inner.title)}, with ${String(count)} step${count === 1 ? '' : 's'}. Let us look inside.`
}

export const negate = (said: string): string => {
  const turned = said.replace(/^(it|they) (\w+?)s\b/, '$1 does not $2')
  return turned === said ? `not: ${said}` : turned
}

const verdictOf = (ok: unknown, said: string | undefined): string => {
  if (ok === true) return said ?? 'all clear'
  if (ok === false) return said === undefined ? 'not clear' : negate(said)
  return ''
}

export const surface: Template = (context, beat) => {
  const inner = innerPlan(planStep(context, beat.focus))
  const output = stepState(context, beat.focus)?.output
  const said = inner.steps.map(okSaid).find((found) => found !== undefined)
  const verdict = verdictOf((output as Value | undefined)?.ok, said)
  const reason = textOf(output, 'reason')
  const score = numberOf(output, 'score')
  const what = [reason, verdict].filter((part) => part !== undefined && part !== '').join(', ')
  return `Back out of the ${lowerFirst(inner.title)}: ${what}${score === undefined ? '' : ` (risk score ${String(Math.round(score * 100) / 100)})`}.`
}

export const wait: Template = (context, beat) => {
  const started = customIn(context, beat, 'wait.started')
  const planned = planStep(context, beat.focus)
  const span = textOf(started, 'for') ?? (planned?.kind === 'wait' ? planned.for : undefined)
  return `Waits ${durationWords(span)}${started.shortened === true ? ', shortened on this test run' : ''}. Sped up here.`
}

const guardOf = (planned: Step | undefined): string => {
  const tries = planned?.retry?.tries
  const bound = planned?.kind === 'tool' && planned.approval !== undefined
  const limit = tries === undefined ? '' : `, at most ${String(tries)} tries`
  return `A guarded change: ${bound ? 'it can only send what was approved' : 'checked before it leaves'}${limit}.`
}

export const write: Template = (context, beat) => {
  const planned = planStep(context, beat.focus)
  const state = stepState(context, beat.focus)
  const guard = guardOf(planned)
  const title = titleAt(context, beat.focus)
  if (state?.status === 'failed')
    return `${title}: it failed, ${state.error ?? 'the service said no'}. ${guard}`
  const said = summarise(state?.output, hintsFor(context, planned))
  return `${title}: ${said === '' ? 'sent' : said}. ${guard}`
}

export const fallback: Template = (context, beat) => {
  const used = customIn(context, beat, 'fallback.used')
  const path = refOf(used, 'fallback')?.path
  const backup = path === undefined ? planStep(context, beat.focus)?.orUse : planStep(context, path)
  const output = path === undefined ? undefined : stepState(context, path)?.output
  const error = textOf(used, 'error')
  const said =
    output === undefined ? '' : `. ${capitalise(summarise(output, hintsFor(context, backup)))}`
  return `It did not work${error === undefined ? '' : ` (${error})`}, so the fallback takes over: ${lowerFirst(cleanTitle(backup?.title ?? 'the backup'))}${said}.`
}

export const notify: Template = (context, beat) => {
  const sent = customIn(context, beat, 'notify.sent')
  const title = titleAt(context, beat.focus)
  const to = textOf(sent, 'to') ?? textOf(sent, 'channel')
  return to === undefined
    ? `${title}.`
    : `${title} in ${to}: ${quoted(textOf(sent, 'preview') ?? '')}.`
}
