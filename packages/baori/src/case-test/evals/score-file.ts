/**
 * The one score file of a project, evals/scores.json, committed beside the cases, so CI judges the score a person
 * measured. A score holds for the digest it was made on: the plan, the models and the cases.
 */
import { createHash } from 'node:crypto'
import { mkdir, readFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import type { Plan } from '@baori/contract'

import { modelsFile } from '../../cli/build/config-files.js'
import { writeWhole } from '../../cli/build/write-whole.js'
import { evalScoresBroken } from '../../errors/make/evals.js'
import type { EvalCase } from './eval-cases.js'
import { keptAfter, type Kept, type Score } from './score.js'

/** The score file, relative to the project. */
export const scoresFile = 'evals/scores.json'

type Json = Readonly<Record<string, unknown>>

/** The scores of a project by agent. */
export type Scores = Readonly<Record<string, Kept>>

const isJson = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isCount = (value: unknown): value is number => Number.isInteger(value) && Number(value) >= 0

const isCase = (value: unknown): boolean =>
  isJson(value) &&
  typeof value.case === 'string' &&
  isCount(value.passes) &&
  isCount(value.tries) &&
  value.tries > 0 &&
  value.passes <= value.tries

const isMoney = (value: unknown): boolean =>
  isJson(value) &&
  typeof value.amount === 'number' &&
  value.amount >= 0 &&
  typeof value.currency === 'string'

const isScore = (value: unknown): value is Score =>
  isJson(value) &&
  typeof value.digest === 'string' &&
  typeof value.measured_at === 'string' &&
  Array.isArray(value.cases) &&
  value.cases.length > 0 &&
  value.cases.every(isCase) &&
  (value.cost === null || isMoney(value.cost))

const isKept = (value: unknown): value is Kept =>
  isJson(value) &&
  isScore(value.measured) &&
  (value.baseline === undefined || isScore(value.baseline))

const textOf = async (file: string): Promise<string | undefined> => {
  try {
    return await readFile(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw error
  }
}

function parsed(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    throw evalScoresBroken(scoresFile, 'it is not JSON')
  }
}

/** Reads the scores. No file means nothing was measured; a broken one is refused, never ignored. */
export async function readScores(root: string): Promise<Scores> {
  const text = await textOf(join(root, scoresFile))
  if (text === undefined) return {}
  const value = parsed(text)
  if (!isJson(value) || !isJson(value.agents))
    throw evalScoresBroken(scoresFile, 'it does not hold agents')
  for (const [agent, kept] of Object.entries(value.agents))
    if (!isKept(kept)) throw evalScoresBroken(scoresFile, `${agent} holds no score`)
  return value.agents as Scores
}

/** Keeps a new measurement of one agent. */
export async function saveScore(root: string, agent: string, score: Score): Promise<void> {
  const before = await readScores(root)
  const agents = { ...before, [agent]: keptAfter(agent, score, before[agent]) }
  const sorted = Object.fromEntries(Object.entries(agents).sort(([a], [b]) => a.localeCompare(b)))
  const file = join(root, scoresFile)
  await mkdir(dirname(file), { recursive: true })
  writeWhole(file, `${JSON.stringify({ format: 1, agents: sorted }, null, 2)}\n`)
}

/** The models an agent runs on and the prompts its plan names, so another agent's prompt leaves its score alone. */
function modelsOf(text: string | undefined, plan: string): unknown {
  if (text === undefined) return null
  const models = JSON.parse(text) as { prompts?: Readonly<Record<string, string>> }
  const prompts = Object.entries(models.prompts ?? {}).filter(([step]) =>
    plan.includes(`"${step}"`),
  )
  return { ...models, prompts }
}

/** What a score is tied to. The version is left out: a new number alone changes nothing an agent does. */
export async function digestOf(
  root: string,
  plan: Plan,
  cases: readonly EvalCase[],
): Promise<string> {
  const rest = { ...plan, version: undefined }
  const models = modelsOf(await textOf(join(root, modelsFile)), JSON.stringify(rest))
  const tested = cases.map(({ name, input, expected }) => ({ name, input, expected }))
  const all = JSON.stringify([rest, models, tested])
  return `sha256:${createHash('sha256').update(all).digest('hex')}`
}
