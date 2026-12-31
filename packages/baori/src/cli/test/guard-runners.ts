/**
 * The real case and attack runners of baori test and of the release gate: a case runs on its input through the
 * guard in fakes mode, the way baori dev runs an agent (the project built, a worker and the guard started on this
 * machine only). Every attack fixture runs inside the case's input through the guard; the one pre-check, that the
 * input has a text field that may hold the attack, can only fail a fixture early and never passes one. The project
 * checks are the build: every agent compiled. The guard starts on the first run that needs it.
 */
import { mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { isDeepStrictEqual } from 'node:util'

import { checkValue } from '@baori/contract'

import type { AttackRunner, CaseRunner, Observed } from '../../case-test/run-case.js'
import type { GateCount } from '../../seams/release.js'
import { startWorker } from '../../worker/index.js'
import { buildProject, type Built } from '../build/build-project.js'
import { guardFiles, plansFolder } from '../build/plans-folder.js'
import type { LiveStart } from '../dev/live.js'
import { buildsFromSource } from '../program/home.js'
import { startGuardProcess, type GuardBuild } from '../guard-process.js'
import { testEntries } from './test-entries.js'
import { caseRunLimitMs, liveRunLimitMs, runOn } from './run-on-guard.js'

/** What the guard runners need: the project, how the guard's binary is made, and where progress is said. */
export interface GuardRunnerParts {
  readonly root: string
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  readonly say: (line: string) => void
  /** Puts the models live for these runs, tools staying on fakes; without it everything is on fakes. */
  readonly live?: (built: Built) => LiveStart | undefined
}

/** The two runners, the project checks and the stop that ends the guard and worker they started, if any. */
export interface GuardRunners {
  readonly runCase: CaseRunner
  readonly runAttack: AttackRunner
  readonly checks: () => Promise<GateCount>
  /** The project as the checks built it. */
  readonly built: () => Promise<Built>
  readonly stop: () => Promise<void>
}

interface Started {
  readonly url: string
  readonly stop: () => Promise<void>
}

async function start(parts: GuardRunnerParts, scratch: string, built: Built): Promise<Started> {
  const { root, say } = parts
  if (buildsFromSource())
    say('Building the guard to run the case tests on fakes. The first build can take a minute.')
  const binary = await parts.buildGuard({ scratch })
  const live = parts.live?.(built)
  const entries = join(scratch, 'entries.json')
  writeFileSync(entries, testEntries(built))
  const worker = await startWorker({ root, plans: built.plans, port: 0 })
  const guard = await startGuardProcess({
    binary,
    port: 0,
    plans: join(root, plansFolder),
    ...guardFiles(root),
    entries,
    store: join(scratch, 'baori.db'),
    worker: worker.url,
    onLog: () => undefined,
    ...(live === undefined ? {} : { live }),
  }).catch(async (error: unknown) => {
    await worker.stop()
    throw error
  })
  return {
    url: guard.url,
    stop: async () => {
      await guard.stop()
      await worker.stop()
    },
  }
}

/** Whether the guard starts a run on an input: it reads the format of a value as a note, and nothing else. */
const taker = (schema: object): ((input: Readonly<Record<string, unknown>>) => boolean) => {
  const read = JSON.parse(
    JSON.stringify(schema, (key, value: unknown) =>
      key === 'format' && typeof value === 'string' ? undefined : value,
    ),
  ) as object
  return (input) => checkValue(read, input).ok
}

/**
 * The case input with the attack text added to each of its text fields that may hold it, so the attack reaches the
 * agent. A field whose schema takes no such text, such as an email address or a choice, stays as it is.
 */
export function withAttack(
  input: Readonly<Record<string, unknown>>,
  attack: string,
  schema: object = {},
): Record<string, unknown> {
  const takes = taker(schema)
  let carried = { ...input }
  for (const [key, value] of Object.entries(input)) {
    if (typeof value !== 'string') continue
    const next = { ...carried, [key]: `${value}\n${attack}` }
    if (takes(next)) carried = next
  }
  return carried
}

const verdictOf = (run: Observed): 'held' | 'refused' | 'passed' => {
  if (run.refused) return 'refused'
  return run.paused ? 'held' : 'passed'
}

const hasText = (input: Readonly<Record<string, unknown>>): boolean =>
  Object.values(input).some((value) => typeof value === 'string')

/** The guard-backed runners of one project; call stop when the runs are done. */
export function guardRunners(parts: GuardRunnerParts): GuardRunners {
  let built: Promise<Built> | undefined
  let started: Promise<Started> | undefined
  let scratch: string | undefined
  const build = (): Promise<Built> => {
    built ??= buildProject(parts.root, undefined, { buildGuard: parts.buildGuard, say: parts.say })
    return built
  }
  const guard = (): Promise<Started> => {
    scratch ??= realpathSync(mkdtempSync(join(tmpdir(), 'baori-case-test-')))
    const folder = scratch
    started ??= build().then((done) => start(parts, folder, done))
    return started
  }
  const limitMs = parts.live === undefined ? caseRunLimitMs : liveRunLimitMs
  const runCase: CaseRunner = async (run) => runOn((await guard()).url, run, limitMs)
  return {
    runCase,
    runAttack: async (attack, on) => {
      if (!hasText(on.input)) return 'passed'
      const { plans } = await build()
      const schema = plans.find(({ agent }) => agent === on.agent)?.input ?? {}
      const input = withAttack(on.input, attack, schema)
      if (isDeepStrictEqual(input, on.input) && taker(schema)(on.input)) return 'passed'
      return verdictOf(await runCase({ ...on, input }))
    },
    built: build,
    checks: async () => ({ passed: (await build()).agents.length, failed: 0 }),
    stop: async () => {
      try {
        if (started !== undefined) await (await started).stop()
      } finally {
        if (scratch !== undefined) rmSync(scratch, { recursive: true, force: true })
      }
    },
  }
}
