/** The eval part of the local gate: what each agent of a project scores on what is about to be released. */
import type { Plan } from '@baori/contract'

import type { Project } from '../../project/load-project.js'
import { evalCasesOf } from './eval-cases.js'
import { digestOf, readScores, type Scores } from './score-file.js'
import { judged, levelOf, measureCommand, type EvalVerdict, type Level } from './score.js'

/** The built project the gate judges. */
export interface Judging {
  readonly project: Pick<Project, 'root' | 'agents' | 'manifest' | 'readOnlyAgents'>
  readonly plans: readonly Plan[]
}

/** Says an agent has no score for what is about to be released: a warning, never a stop. */
const unmeasured = (
  agent: string,
  level: Level,
  { why, next }: { why: string; next: string },
): EvalVerdict => ({
  agent,
  state: 'not-measured',
  level: level.number,
  lines: [`${agent}: not measured, ${why}. Next: ${next}`],
})

async function verdictOf(judging: Judging, agent: string, scores: Scores): Promise<EvalVerdict> {
  const { project, plans } = judging
  const manifest = project.manifest(agent)
  const level = levelOf(manifest)
  const cases = await evalCasesOf(project.root, agent, manifest)
  if (cases.length === 0) {
    const next = `npx baori make:eval ${agent}`
    return unmeasured(agent, level, { why: 'it has no eval cases', next })
  }
  const kept = scores[agent]
  const plan = plans.find((one) => one.agent === agent)
  const next = measureCommand(agent)
  if (kept === undefined || plan === undefined)
    return unmeasured(agent, level, { why: 'no run on its real models was made', next })
  if ((await digestOf(project.root, plan, cases)) !== kept.measured.digest) {
    const why = 'its last score is from another plan, model or set of cases'
    return unmeasured(agent, level, { why, next })
  }
  return judged(agent, kept, level)
}

/** Judges every agent of the project; an agent of a module package has its evals in its own package. */
export async function judgeEvals(judging: Judging): Promise<readonly EvalVerdict[]> {
  const { project } = judging
  const scores = await readScores(project.root)
  const own = project.agents.filter((agent) => project.readOnlyAgents?.has(agent) !== true)
  return Promise.all(own.map((agent) => verdictOf(judging, agent, scores)))
}
