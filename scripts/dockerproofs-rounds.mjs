// The Docker proofs in two rounds: every package but the connector at the set width, then the connector alone, one
// package at a time, since beside the others its race build and containers ran a 16 GB machine out of memory
// (TD-01M8XZ01TXYGHKHQ04ZW59DYAS). BAORI_DOCKERPROOFS_ROUND set to rest or connector runs one round only, so CI runs
// each round on a runner of its own; the connector round alone is verbose, so a hang shows the proof it stopped in.
// BAORI_SHARD splits the rest round further over several runners, dealt by the measured seconds of each package
// (scripts/checks/shard.mjs). A package longer than a runner's share is dealt in parts, each part some of its tests.
import { spawnSync } from 'node:child_process'
import process from 'node:process'

import { shardOf, sliceOf, weightsOf } from './checks/shard.mjs'
import { startWatch } from './dockerproofs-watch.mjs'

/**
 * BAORI_DOCKERPROOFS_RUN (a go test -run pattern) or BAORI_DOCKERPROOFS_PATH (one package) runs one proof alone,
 * verbose; BAORI_DOCKERPROOFS_ROUND runs one round; otherwise the proofs run in two rounds.
 */
export async function proofRun({
  goTest,
  flags,
  jobs,
  options,
  env = process.env,
  list = spawnSync,
}) {
  const stopWatch = startWatch(env)
  try {
    return await chosenRun({ goTest, flags, jobs, options, env, list })
  } finally {
    stopWatch()
  }
}

function chosenRun({ goTest, flags, jobs, options, env, list }) {
  const run = env.BAORI_DOCKERPROOFS_RUN
  const path = env.BAORI_DOCKERPROOFS_PATH || './...'
  if (run || path !== './...')
    return goTest([...flags, ...(run ? ['-v', '-run', run] : []), path], options)
  const round = env.BAORI_DOCKERPROOFS_ROUND
  if (round === 'rest') return restRound({ goTest, flags, options, list, shard: shardOf(env) })
  if (round === 'connector') return goTest([...alone(flags, jobs), '-v', ALONE], options)
  if (round) throw new Error(`BAORI_DOCKERPROOFS_ROUND is rest or connector, not ${round}`)
  return inTwoRounds({ goTest, flags, jobs, options, list })
}

/**
 * The packages dealt in parts, and in how many. A part runs with no other package beside it, and the build
 * of the package is in its seconds in weights.json.
 */
export const PARTS = {
  'github.com/baori-ai/baori/runtime/cmd/deploy': 2,
  'github.com/baori-ai/baori/runtime/cmd/guard': 2,
}

/** What the rest round deals: each package once, and one longer than a runner's share as its parts. */
export const restItems = (packages) =>
  packages.flatMap((name) =>
    Array.from({ length: PARTS[name] ?? 1 }, (_, at) =>
      PARTS[name] === undefined ? name : `${name}#${String(at + 1)}/${String(PARTS[name])}`,
    ),
  )

/**
 * The go test arguments of one part: the package's own tests by name, each in exactly one part. The few tests that hold
 * most of a package's seconds are weighed, so two of them are never dealt to one part.
 */
export const partArgs = (item, { flags, options, list = spawnSync }) => {
  const [name, part] = item.split('#')
  const tags = ['-race', '-tags', 'dockerproofs']
  const listed = list('go', ['test', ...tags, '-list', '.', name], { ...options, encoding: 'utf8' })
  if (listed.status !== 0) throw new Error(`go test -list failed: ${listed.stderr}`)
  const tests = listed.stdout.split('\n').filter((line) => /^(?:Test|Example|Fuzz)/u.test(line))
  const chosen = sliceOf(tests, shardOf({ BAORI_SHARD: part }), {
    ...{ lanes: 1, other: 1 },
    seconds: weightsOf('dockerproofs').longTests,
  })
  return [...flags, '-run', `^(${chosen.join('|')})$`, name]
}

async function restRound({ goTest, flags, options, list, shard }) {
  const packages = packagesBut(options, list)
  if (shard === undefined) return goTest([...flags, ...packages], options)
  const items = sliceOf(restItems(packages), shard, weightsOf('dockerproofs'))
  const whole = items.filter((item) => !item.includes('#'))
  const runs = [
    ...items
      .filter((item) => item.includes('#'))
      .map((item) => partArgs(item, { flags, options, list })),
    ...(whole.length === 0 ? [] : [[...flags, ...whole]]),
  ]
  const results = []
  for (const args of runs) results.push(await goTest(args, options))
  return joined(results)
}

/** One result of several runs: the first failing status and every failure line. */
const joined = (results) => ({
  status: results.find(({ status }) => status !== 0)?.status ?? 0,
  failed: results.flatMap(({ failed }) => failed),
})

const alone = (flags, jobs) => flags.map((one) => (one === jobs ? '-p=1' : one))

export const ALONE = 'github.com/baori-ai/baori/runtime/cmd/connector'

/** The module's packages under the dockerproofs tag, without the one that runs alone. */
export const packagesBut = (options, list = spawnSync) => {
  const listed = list('go', ['list', '-tags', 'dockerproofs', './...'], {
    ...options,
    encoding: 'utf8',
  })
  if (listed.status !== 0) throw new Error(`go list failed: ${listed.stderr}`)
  return listed.stdout.split('\n').filter((one) => one !== '' && one !== ALONE)
}

/** Runs the two rounds with goTest and returns one result: the first failing status and every failure line. */
export async function inTwoRounds({ goTest, flags, jobs, options, list = spawnSync }) {
  const rest = await goTest([...flags, ...packagesBut(options, list)], options)
  const last = await goTest([...alone(flags, jobs), ALONE], options)
  return joined([rest, last])
}
