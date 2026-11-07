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
  const answer = await swapped(guardUrl, worker.url, landed.digests).catch(
    async (error: unknown) => {
      await worker.stop()
      throw error
    },
  )
  if (answer.ok) {
    const { generation } = (await answer.json()) as { generation: number }
    stage.onSwapped(worker, generation)
    keepSamples(stage, landed.samples)
    io.out(
      'Rebuilt: new runs use the new plans, and runs under way keep the worker they started on.',
    )
    for (const line of waysBlock(builtEntries(root))) io.out(line)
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
      error instanceof BuildError && error.code === 'rebuild-kept'
        ? error
        : rebuildKept(sentenceOf(error))
    stage.io.err(kept.message)
    return 'done'
  }
}
