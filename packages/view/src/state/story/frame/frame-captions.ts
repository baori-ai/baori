import type { Plan, Step } from '@baori/contract'

import { grouped } from '../../plan-lookup.js'
import { innerPlan } from '../caption-flow.js'
import { capitalise, lowerFirst } from '../words.js'

const NUMBER_WORDS = ['one', 'two', 'three', 'four', 'five', 'six'] as const

/** A count in words from one to six, then in digits. */
export const numberWord = (count: number): string => NUMBER_WORDS[count - 1] ?? String(count)

const counted = (count: number, one: string, many: string): readonly string[] => {
  if (count === 0) return []
  return [count === 1 ? one : `${numberWord(count)} ${many}`]
}

const plainId = (id: string): string => id.replace(/[A-Z]/g, (letter) => ` ${letter.toLowerCase()}`)

const designSteps = (plan: Plan): readonly Step[] =>
  plan.steps.flatMap((step) =>
    step.kind === 'parallel' ? [step, ...(grouped(step) ?? [])] : [step],
  )

const isWrite = (step: Step): boolean => step.kind === 'tool' && step.access === 'write'

const writesOf = (writes: readonly Step[]): readonly string[] => {
  const [only] = writes
  if (only !== undefined && writes.length === 1) return [`a guarded ${plainId(only.id)}`]
  return counted(writes.length, '', 'guarded writes')
}

/** What the builders designed in: the plan's top steps and parallel children, never deeper. */
export const designedIn = (plan: Plan): readonly string[] => {
  const steps = designSteps(plan)
  const count = (kind: Step['kind']): number => steps.filter((step) => step.kind === kind).length
  return [
    ...steps
      .filter((step) => step.kind === 'agent')
      .map((step) => `a ${lowerFirst(innerPlan(step).title)}`),
    ...counted(count('approval'), 'an approval', 'approvals'),
    ...counted(count('gate'), 'one check', 'checks'),
    ...writesOf(steps.filter(isWrite)),
    ...counted(steps.filter((step) => step.orUse !== undefined).length, 'a fallback', 'fallbacks'),
  ]
}

/** A text with words in it, or undefined. */
export const filled = (text: string | undefined): string | undefined =>
  text === undefined || text.trim() === '' ? undefined : text

/** The plan's own title, or its agent's name when it has none. */
export const planTitle = (plan: Plan): string => filled(plan.title) ?? plan.agent

/** The team the promise names, when it names one. */
export const teamOf = (plan: Plan): string | undefined => filled(plan.manifest?.owner?.team)

/** The title caption: the plan's title and the agent's job, word for word. */
export const titleCaption = (plan: Plan): string => {
  const job = filled(plan.manifest?.job)
  return job === undefined ? `${planTitle(plan)}.` : `${planTitle(plan)}. ${job}`
}

const builtBy = (team: string | undefined, designed: string): string | undefined => {
  if (team === undefined) return designed === '' ? undefined : capitalise(designed)
  return designed === '' ? `Built by the ${team} team` : `Built by the ${team} team: ${designed}`
}

/** The credits caption: who built it and what they designed in, leaving out what is missing. */
export const creditsCaption = (plan: Plan): string => {
  const said = builtBy(teamOf(plan), designedIn(plan).join(', '))
  return said === undefined ? 'Built with Baori.' : `${said}. Built with Baori.`
}
