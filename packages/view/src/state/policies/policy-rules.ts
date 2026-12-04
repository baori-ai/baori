import type { Envelope, Plan, Step } from '@baori/contract'

import { numberedSteps, type NumberedStep } from '../parts/plan-parts.js'
import { ruleChips } from '../parts/rule-chips.js'
import { moneyWords } from '../story/words.js'

/**
 * An agent's policies, from its compiled plan only: the job, the owner, the risk, up to three plain lines, then the
 * calm rule list. A group the plan says nothing about is left out; nothing is filled in.
 */

export type GroupId = 'never' | 'asks' | 'spend' | 'use' | 'data'

export interface PolicyGroup {
  readonly id: GroupId
  readonly title: string
  readonly lines: readonly string[]
}

/** One step with a rule of its own: its number, its title and its rule words. */
export interface StepRule {
  readonly number: number
  readonly title: string
  readonly words: string
}

export interface Policy {
  readonly agent: string
  readonly name: string
  readonly about: string
  readonly job?: string
  readonly summary: readonly string[]
  readonly groups: readonly PolicyGroup[]
  readonly stepRules: readonly StepRule[]
}

const GROUP_TITLES: Readonly<Record<GroupId, string>> = {
  never: 'Never',
  asks: 'Asks a person',
  spend: 'May spend',
  use: 'May use',
  data: 'Data',
}

const SUMMARY_LINES = 3

const envelopeWords = (envelope: Envelope): string =>
  [
    envelope.money === undefined
      ? undefined
      : moneyWords(envelope.money.amount, envelope.money.currency),
    envelope.tokens === undefined ? undefined : `${String(envelope.tokens)} tokens`,
    envelope.steps === undefined ? undefined : `${String(envelope.steps)} steps`,
    envelope.time,
  ]
    .filter((word) => word !== undefined)
    .join(', ')

const spendLines = (plan: Plan): readonly string[] => {
  const { run, month, park } = plan.budget ?? {}
  return [
    ...(run === undefined ? [] : [`Up to ${envelopeWords(run)} a run`]),
    ...(month === undefined ? [] : [`Up to ${envelopeWords(month)} a month`]),
    ...(park === undefined
      ? []
      : [
          `At its limit it waits up to ${park.wait} for a person, who may raise it to ${envelopeWords(park.most)}`,
        ]),
  ]
}

type ApprovalStep = Extract<Step, { readonly kind: 'approval' }>

const approvalLine = (step: ApprovalStep): string => {
  const label = step.condition?.label
  return [
    `${step.approvers.join(', ')} approve${label === undefined ? '' : ` ${label}`}`,
    ...(step.within === undefined ? [] : [`within ${step.within}`]),
    ...(step.remindAfter === undefined ? [] : [`reminded after ${step.remindAfter}`]),
    ...(step.escalateTo === undefined
      ? []
      : [
          `then ${step.escalateTo.join(', ')}${step.escalateAfter === undefined ? '' : ` after ${step.escalateAfter}`}`,
        ]),
  ].join(', ')
}

const leaves = (plan: Plan): readonly Step[] => numberedSteps(plan.steps).map(({ step }) => step)

const askLines = (plan: Plan): readonly string[] =>
  leaves(plan).flatMap((step) => (step.kind === 'approval' ? [approvalLine(step)] : []))

const toolLine = (step: Step): readonly string[] => {
  if (step.kind !== 'tool') return []
  const how = step.access === 'write' ? 'writes' : 'reads'
  const through = step.connection === undefined ? '' : ` through ${step.connection}`
  const hosts = step.hosts === undefined ? '' : `, reaching ${step.hosts.join(', ')}`
  return [`${step.service ?? step.tool}: ${step.tool} ${how}${through}${hosts}`]
}

const unique = (lines: readonly string[]): readonly string[] => [...new Set(lines)]

const toolLines = (plan: Plan): readonly string[] => unique(leaves(plan).flatMap(toolLine))

const stepDataLine = (step: Step): readonly string[] => {
  if (step.kind === 'knowledge' && step.dataClass !== undefined)
    return [`Searches ${step.set}, ${step.dataClass} data`]
  if (step.kind === 'memory' && step.keepDays !== undefined)
    return [`Keeps ${step.memory} for ${String(step.keepDays)} days after its last write`]
  return []
}

const dataLines = (plan: Plan): readonly string[] => [
  ...(plan.captureContent === undefined
    ? []
    : [
        plan.captureContent ? 'Run content may leave in traces' : 'Run content stays out of traces',
      ]),
  ...(plan.runFolderDays === undefined
    ? []
    : [`Run files are kept ${String(plan.runFolderDays)} days after a run ends`]),
  ...unique(leaves(plan).flatMap(stepDataLine)),
]

const groupsOf = (plan: Plan): readonly PolicyGroup[] => {
  const lines: Readonly<Record<GroupId, readonly string[]>> = {
    never: plan.manifest?.never ?? [],
    asks: askLines(plan),
    spend: spendLines(plan),
    use: toolLines(plan),
    data: dataLines(plan),
  }
  return (Object.keys(GROUP_TITLES) as GroupId[])
    .filter((id) => lines[id].length > 0)
    .map((id) => ({ id, title: GROUP_TITLES[id], lines: lines[id] }))
}

/** Each numbered step that carries a rule, with its rule words in one line. */
export const stepRules = (plan: Plan): readonly StepRule[] =>
  numberedSteps(plan.steps).flatMap(({ number, step }: NumberedStep) => {
    const chips = ruleChips(step)
    if (chips.length === 0) return []
    return [
      { number, title: step.title ?? step.id, words: chips.map(({ word }) => word).join(' · ') },
    ]
  })

const aboutOf = (plan: Plan, name: string): string => {
  const owner = plan.manifest?.owner?.team ?? plan.manifest?.owner?.person
  return [
    `${name} agent`,
    ...(plan.risk === undefined ? [] : [`${plan.risk} risk`]),
    ...(owner === undefined ? [] : [`owned by ${owner}`]),
  ].join(' · ')
}

/** An agent's policies, read from its compiled plan. */
export const policyRules = (plan: Plan): Policy => {
  const name = plan.title ?? plan.agent
  const job = plan.manifest?.job
  return {
    agent: plan.agent,
    name,
    about: aboutOf(plan, name),
    ...(job === undefined ? {} : { job }),
    summary: (plan.manifest?.success ?? []).slice(0, SUMMARY_LINES),
    groups: groupsOf(plan),
    stepRules: stepRules(plan),
  }
}
