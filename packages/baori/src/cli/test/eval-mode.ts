/**
 * baori test --evals: runs the eval cases of the agents. On fakes each case runs once, which checks the case and says
 * nothing of reliability. With --live each runs three times on the real models: the most it can spend is said first,
 * a person agrees, and the score is kept for the gate.
 */
import { walkPlan, type Plan } from '@baori/contract'

import { evalCasesOf, type EvalCase } from '../../case-test/evals/eval-cases.js'
import { measure, type Measured } from '../../case-test/evals/measure.js'
import { digestOf, readScores, saveScore, scoresFile } from '../../case-test/evals/score-file.js'
import { judged, levelOf, spoken, TRIES, type Money } from '../../case-test/evals/score.js'
import type { CaseRunner } from '../../case-test/run-case.js'
import { evalNoLimit, evalNotConfirmed, evalUnknownAgent } from '../../errors/make/evals.js'
import type { Built } from '../build/build-project.js'
import { terminalConfirm, type Confirm } from '../connections/confirm.js'
import { goLive, type LiveStart } from '../dev/live.js'
import type { GuardBuild } from '../guard-process.js'
import type { Io } from '../io.js'
import type { EvalFlags } from './eval-flags.js'
import { guardRunners } from './guard-runners.js'

/** What baori test --evals runs through; a test gives its own project and runner. */
export interface EvalSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  readonly terminal?: () => Confirm | undefined
  readonly evals?:
    undefined | { readonly built: () => Promise<Built>; readonly runCase: CaseRunner }
}

/** One agent with its plan and its cases. */
interface Entry {
  readonly agent: string
  readonly plan: Plan
  readonly cases: readonly EvalCase[]
}

interface Running extends Built {
  readonly runCase: CaseRunner
  readonly io: Io
}

/** The agents to run: the one asked for, else every agent of the project itself. */
async function entriesOf({ project, plans, io }: Running, asked?: string): Promise<Entry[]> {
  if (asked !== undefined && !project.agents.includes(asked))
    throw evalUnknownAgent(asked, project.agents)
  const entries: Entry[] = []
  for (const agent of asked === undefined ? project.agents : [asked]) {
    const cases = await evalCasesOf(project.root, agent, project.manifest(agent))
    const plan = plans.find((one) => one.agent === agent)
    if (cases.length === 0 || plan === undefined)
      io.out(`${agent}: not measured, it has no eval cases. Next: npx baori make:eval ${agent}`)
    else entries.push({ agent, plan, cases })
  }
  return entries
}

/** The most the runs of one agent can spend: its run budget for every run. */
function mostOf({ agent, plan, cases }: Entry): Money & { readonly runs: number } {
  const money = plan.budget?.run?.money
  if (money === undefined) throw evalNoLimit(agent)
  const runs = cases.length * TRIES
  return { amount: money.amount * runs, currency: money.currency, runs }
}

/** Says the most each agent can spend and asks a person, who can agree beforehand with --yes. */
async function agreed(entries: readonly Entry[], flags: EvalFlags, run: EvalSeams & { io: Io }) {
  for (const entry of entries) {
    const most = mostOf(entry)
    run.io.out(
      `${entry.agent}: ${String(most.runs)} runs on real models, at most ${spoken(most)} in all, by its run budget.`,
    )
  }
  if (flags.yes) return
  const ask = (run.terminal ?? terminalConfirm)()
  if (ask === undefined || !(await ask('Spend up to that on the real models?')))
    throw evalNotConfirmed()
}

const caseLines = ({ cases }: Measured): string[] =>
  cases.map(({ case: name, passes }) => `  ${passes > 0 ? 'pass' : 'FAIL'} ${name}`)

/** Runs the cases once on fakes. Its result is of the code around the models, so no score comes of it. */
async function onFakes(running: Running, entries: readonly Entry[]): Promise<number> {
  const { io, project, runCase } = running
  let passed = true
  for (const { agent, cases } of entries) {
    const found = await measure({ root: project.root, agent, cases, tries: 1 }, runCase)
    io.out(`${agent}, on fakes:`)
    for (const line of caseLines(found)) io.out(line)
    passed &&= found.cases.every(({ passes }) => passes > 0)
  }
  if (entries.length > 0)
    io.out('Fakes answer for the models here, so this is no score. Measure one with --live.')
  return passed ? 0 : 1
}

/** Measures each agent and keeps its score as soon as it is known, so a later failure loses none. */
async function onModels(running: Running, entries: readonly Entry[]): Promise<number> {
  const { io, project, runCase } = running
  let blocked = false
  for (const { agent, plan, cases } of entries) {
    const found = await measure({ root: project.root, agent, cases, tries: TRIES }, runCase)
    const digest = await digestOf(project.root, plan, cases)
    await saveScore(project.root, agent, {
      digest,
      measured_at: new Date().toISOString(),
      ...found,
    })
    const kept = (await readScores(project.root))[agent]
    if (kept === undefined) continue
    const verdict = judged(agent, kept, levelOf(project.manifest(agent)))
    for (const line of verdict.lines) io.out(line)
    io.out(`  A run cost ${found.cost === null ? 'an unknown amount' : spoken(found.cost)}.`)
    blocked ||= verdict.state === 'blocked'
  }
  if (entries.length > 0) io.out(`Kept in ${scoresFile}. Commit it, so CI judges the same score.`)
  return blocked ? 1 : 0
}

/** Puts the models live; agents that ask no model have none to start and run as they do live. */
function modelsLive({ project, plans }: Built, io: Io, agent?: string): LiveStart | undefined {
  const measured = plans.filter((plan) => agent === undefined || plan.agent === agent)
  const asking: string[] = []
  for (const plan of measured)
    walkPlan(plan, (step, path) => {
      if (step.kind === 'ai') asking.push(path)
    })
  return asking.length > 0 ? goLive(project.root, { plans: measured }, io) : undefined
}

/** Runs the evals of the project as the flags ask. */
export async function evalMode(flags: EvalFlags, io: Io, seams: EvalSeams): Promise<number> {
  const live = (built: Built) => modelsLive(built, io, flags.agent)
  const runners = {
    ...guardRunners({
      root: io.cwd,
      buildGuard: seams.buildGuard,
      say: io.err,
      ...(flags.live ? { live } : {}),
    }),
    ...seams.evals,
  }
  try {
    const running = { ...(await runners.built()), runCase: runners.runCase, io }
    const entries = await entriesOf(running, flags.agent)
    if (!flags.live) return await onFakes(running, entries)
    if (entries.length > 0) await agreed(entries, flags, { ...seams, io })
    return await onModels(running, entries)
  } finally {
    await runners.stop()
  }
}
