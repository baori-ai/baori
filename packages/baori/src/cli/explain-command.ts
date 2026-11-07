import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { checkPlan, type Plan } from '@baori/contract'
import { explainSteps } from '@baori/contract/explain'

import { explainBadPlan, explainNoPlan, explainUnknownAgent } from '../errors/cli.js'
import { plansFolder } from './build/plans-folder.js'
import type { Io } from './io.js'

const NO_SENTENCE = 'A step with no sentence'

const planNames = (folder: string): readonly string[] => {
  try {
    return readdirSync(folder)
      .filter((name) => name.endsWith('.json') && !name.startsWith('.'))
      .map((name) => name.slice(0, -'.json'.length))
      .sort()
  } catch {
    return []
  }
}

const readPlan = (folder: string, agent: string): Plan => {
  const file = `${plansFolder}/${agent}.json`
  let value: unknown
  try {
    value = JSON.parse(readFileSync(join(folder, `${agent}.json`), 'utf8')) as unknown
  } catch {
    throw explainBadPlan(file)
  }
  const checked = checkPlan(value)
  if (!checked.ok) throw explainBadPlan(file)
  return checked.value
}

/** The paragraph of a plan: its own sentences in flow order, from the one function the view uses. */
export const paragraphOf = (plan: Pick<Plan, 'steps'>): string =>
  `${explainSteps(plan)
    .map(({ title }) => title ?? NO_SENTENCE)
    .join('. ')}.`

/** baori explain: reads the plan the guard would load. It compiles nothing and calls no model and no network. */
export function explainCommand(agent: string, io: Io): Promise<number> {
  const folder = join(io.cwd, plansFolder)
  const known = planNames(folder)
  if (known.length === 0) throw explainNoPlan(agent)
  if (!known.includes(agent)) throw explainUnknownAgent(agent, known)
  io.out(paragraphOf(readPlan(folder, agent)))
  return Promise.resolve(0)
}
