import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseEnv } from 'node:util'

import { checkModels, type Models, type Plan } from '@baori/contract'

import {
  commandEnvironment,
  dropFromEnvironment,
  environmentWith,
  type Environment,
} from '../../config.js'
import type { Io } from '../io.js'
import { devLiveGrey, devLiveNoModels } from '../../errors/config/live.js'
import { modelsFile } from '../build/config-files.js'
import { printDoctor } from '../doctor/doctor-command.js'
import { doctorReport } from '../doctor/doctor-report.js'
import type { Health } from '../../connections/health.js'

/** What dev --live starts the guard with: its flags, the keys it alone gets, and the lines it prints. */
export interface LiveStart {
  readonly flags: readonly string[]
  readonly keys: Readonly<Record<string, string>>
  readonly lines: readonly string[]
  /** The granted connections whose tools the guard calls live, when the project turned that on. */
  readonly tools?: readonly string[]
}

/** What dev built: its plans, and whether the project turned live tools on in baori.config.ts. */
export interface Built {
  readonly plans: readonly Plan[]
  readonly liveTools?: boolean
}

const toolsLine = {
  fakes: 'Models are live: AI steps spend real tokens. Tools stay on fakes.',
  live:
    'Models and tools are live: AI steps spend real tokens, and each granted tool the guard ' +
    'calls live reaches its vendor through the fence, with the same grants and approvals.',
}

function modelsOf(root: string): Models {
  try {
    const checked = checkModels(JSON.parse(readFileSync(join(root, modelsFile), 'utf8')))
    if (checked.ok) return checked.value
  } catch {
    throw devLiveNoModels()
  }
  throw devLiveNoModels()
}

function dotenvOf(root: string): Environment {
  try {
    return parseEnv(readFileSync(join(root, '.env'), 'utf8'))
  } catch {
    return {}
  }
}

/** The values of the named env keys, the environment first and then .env, for the guard alone. */
export function keyValues(
  root: string,
  keys: readonly string[],
  environment: Environment,
): Record<string, string> {
  const file = dotenvOf(root)
  return Object.fromEntries(keys.map((key) => [key, environment[key] ?? file[key] ?? '']))
}

const tierLine = (name: string, models: Models): string =>
  `  ${name}: ${(models.models[name] ?? []).map((m) => `${m.driver}:${m.model}`).join(', then ')}`

const budgetLine = (plan: Plan): string => {
  const money = plan.budget?.run?.money
  const budget = money === undefined ? 'no run budget' : `${String(money.amount)} ${money.currency}`
  return `  ${plan.agent}: ${budget} per run`
}

/** The models file's connections: every one a model tier names. */
const usedBy = (models: Models): Set<string> =>
  new Set(Object.values(models.models).flatMap((list) => list.map((m) => m.connection)))

/** Prints the doctor table: judged on live under --live, information only on fakes. */
export function showDoctor(root: string, live: boolean, io: Io): void {
  const mode = live ? 'live' : 'fakes'
  printDoctor(doctorReport({ root, mode, environment: commandEnvironment() }), io, mode)
}

/** The connections dev --live must see green, or the refusal naming each grey one. */
function neededRows(
  root: string,
  models: Models,
  { liveTools, environment }: { liveTools: boolean; environment: Environment },
): Health[] {
  const used = usedBy(models)
  const report = doctorReport({ root, mode: 'live', environment })
  const rows = report.connections.filter((row) => used.has(row.name) || (liveTools && row.granted))
  const grey = rows.filter((row) => row.state === 'grey')
  if (grey.length === 0) return rows
  throw devLiveGrey(
    grey.map((row) => ({
      name: row.name,
      kind: used.has(row.name) ? 'model' : 'tool',
      missing: row.missing,
      ...(row.help !== undefined && { help: row.help }),
      ...(row.start !== undefined && { start: row.start }),
    })),
  )
}

/**
 * Checks every model connection the models file names is green, granted or not (the guard stops on a
 * missing key), and every granted tool connection when live tools are on, then gives the guard's flags,
 * the keys only the guard receives, and the lines that say what is live. A grey one stops dev
 * before anything starts, naming each connection, its kind and its env key.
 */
export function liveStart(
  root: string,
  { plans, liveTools = false }: Built,
  environment: Environment,
): LiveStart {
  const models = modelsOf(root)
  const rows = neededRows(root, models, { liveTools, environment })
  const wanted = connectionKeys(
    root,
    rows.map((row) => row.name),
  )
  const values = keyValues(root, wanted, environment)
  return {
    flags: [
      '--models',
      join(root, modelsFile),
      '--models-live',
      ...(liveTools ? ['--mode', 'live'] : []),
    ],
    keys: values,
    ...(liveTools && { tools: rows.map((row) => row.name) }),
    lines: [
      toolsLine[liveTools ? 'live' : 'fakes'],
      ...Object.keys(models.models)
        .sort()
        .map((name) => tierLine(name, models)),
      'Run budgets:',
      ...plans.map(budgetLine),
    ],
  }
}

function connectionKeys(root: string, names: readonly string[]): string[] {
  const compiled = JSON.parse(readFileSync(join(root, '.baori/connections.json'), 'utf8')) as {
    connections: Record<string, { env: { key: string }[] }>
  }
  return names.flatMap((name) => (compiled.connections[name]?.env ?? []).map(({ key }) => key))
}

/** Checks the model connections, prints what is live and takes the keys out of this process. */
export function goLive(root: string, built: Built, io: Io): LiveStart {
  const live = liveStart(root, built, commandEnvironment())
  dropFromEnvironment(Object.keys(live.keys))
  for (const line of live.lines) io.out(line)
  return live
}

/** The guard's extra flags and environment: none without --live, so its start is as before. */
export function liveSpawn(live: LiveStart | undefined): {
  readonly flags: readonly string[]
  readonly options: { readonly env?: NodeJS.ProcessEnv }
} {
  if (live === undefined) return { flags: [], options: {} }
  return { flags: live.flags, options: { env: environmentWith(live.keys) } }
}
