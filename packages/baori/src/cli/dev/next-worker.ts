import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { checkPlan, type Plan } from '@baori/contract'

import { BuildError } from '../../errors/BuildError.js'
import { rebuildKept } from '../../errors/cli.js'
import { loadProject } from '../../project/load-project.js'
import { startWorker, type RunningWorker } from '../../worker/index.js'
import type { Io } from '../io.js'
import { plansFolder } from '../build/plans-folder.js'
import { builtEntries, waysBlock } from '../entries/ways-block.js'
import { devBearer } from './dev-key.js'
import { projectSamples, writeSamples, type ProjectSamples } from './samples.js'

/** The plans a new worker starts on, and the digests the guard must read for the swap to hold. */
export interface LandedPlans {
  readonly plans: readonly Plan[]
  readonly digests: Readonly<Record<string, string>>
}

/** What a rebuild needs from dev. */
export interface NextWorkerStage {
  readonly root: string
  readonly guardUrl: string
  readonly samples: string
  readonly io: Io
  readonly start?: typeof startWorker
  /** Starts the guard again beside the new worker, in place of a swap, when the guard must read its files anew. */
  readonly restart?: (worker: RunningWorker) => Promise<void>
  readonly onSwapped: (worker: RunningWorker, generation: number) => void
}

function planOf(folder: string, name: string): { plan: Plan; digest: string } {
  const text = readFileSync(join(folder, name), 'utf8')
  let value: unknown
  try {
    value = JSON.parse(text) as unknown
  } catch {
    throw rebuildKept(`${plansFolder}/${name} is not valid JSON`)
  }
  const checked = checkPlan(value)
  if (!checked.ok) throw rebuildKept(`${plansFolder}/${name} is not a valid plan`)
  return { plan: checked.value, digest: createHash('sha256').update(text).digest('hex') }
}

/** Reads and checks the whole set. A file that is not a plan, or no file at all, stops the rebuild. */
export function readLandedPlans(root: string): LandedPlans {
  const folder = join(root, plansFolder)
  const names = readdirSync(folder).filter(
    (name) => name.endsWith('.json') && !name.startsWith('.'),
  )
  if (names.length === 0) throw rebuildKept(`${plansFolder} holds no plan`)
  const read = names.map((name) => planOf(folder, name))
  return {
    plans: read.map(({ plan }) => plan),
    digests: Object.fromEntries(read.map(({ plan, digest }) => [plan.agent, digest])),
  }
}

async function swapped(guardUrl: string, worker: string, digests: LandedPlans['digests']) {
  return fetch(`${guardUrl}/api/reload`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devBearer },
    body: JSON.stringify({ worker, digests }),
  })
}

/** The errors whose own sentence is the whole story: with the guard gone, no old plans stay. */
const saidWhole: ReadonlySet<string> = new Set(['rebuild-kept', 'guard-stopped'])

const sentenceOf = (error: unknown): string =>
  (error instanceof Error ? error.message : String(error)).split('\n')[0] ?? ''

const refusalOf = async (answer: Response): Promise<string> =>
  ((await answer.json()) as { error: string }).error

/** The swap has landed by now, so samples that cannot be written are said as just that. */
function keepSamples({ io, samples }: NextWorkerStage, held: ProjectSamples): void {
  try {
    writeSamples(held, samples)
  } catch (error) {
    io.err(
      `The new plans landed, but the samples could not be written, so Play keeps the old ones: ${sentenceOf(error)}`,
    )
  }
}

const exchanged =
  'Rebuilt: new runs use the new plans, and runs under way keep the worker they started on.'
const restarted =
  'Rebuilt: the guard started again on the new config, and runs under way go on from their record.'

function landedOn(stage: NextWorkerStage, samples: ProjectSamples, said: string): void {
  keepSamples(stage, samples)
  stage.io.out(said)
  for (const line of waysBlock(builtEntries(stage.root))) stage.io.out(line)
}

async function offer(
  stage: NextWorkerStage,
  landed: LandedPlans & { readonly samples: ProjectSamples },
  lastTry: boolean,
): Promise<'done' | 'again'> {
  const { io, root, guardUrl } = stage
  const onLog = (line: string): void => {
    io.out(`worker: ${line}`)
  }
  const start = stage.start ?? startWorker
  const worker = await start({ root, plans: landed.plans, port: 0, onLog })
  if (stage.restart !== undefined) {
    await stage.restart(worker).catch(async (error: unknown) => {
      await worker.stop()
      throw error
    })
    landedOn(stage, landed.samples, restarted)
    return 'done'
  }
  const answer = await swapped(guardUrl, worker.url, landed.digests).catch(
    async (error: unknown) => {
      await worker.stop()
      throw error
    },
  )
  if (answer.ok) {
    const { generation } = (await answer.json()) as { generation: number }
    stage.onSwapped(worker, generation)
    landedOn(stage, landed.samples, exchanged)
    return 'done'
  }
  await worker.stop()
  if (answer.status === 409 && !lastTry) return 'again'
  throw rebuildKept(await refusalOf(answer))
}

/**
 * Starts a worker on the landed set and offers it to the guard. On any failure the new worker stops,
 * the old pair stays, and dev says why in one sentence. A 409 means a newer build landed mid-swap,
 * or a set the guard will never take, which is why the last try says the guard's sentence.
 */
export async function nextWorker(
  stage: NextWorkerStage,
  lastTry = false,
): Promise<'done' | 'again'> {
  try {
    const landed = readLandedPlans(stage.root)
    const samples = projectSamples(await loadProject(stage.root))
    return await offer(stage, { ...landed, samples }, lastTry)
  } catch (error) {
    const kept =
      error instanceof BuildError && saidWhole.has(error.code)
        ? error
        : rebuildKept(sentenceOf(error))
    stage.io.err(kept.message)
    return 'done'
  }
}
