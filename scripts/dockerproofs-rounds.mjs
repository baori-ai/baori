// The Docker proofs in two rounds: every package but the connector at the set width, then the connector alone, one
// package at a time, since beside the others its race build and containers ran a 16 GB machine out of memory
// (TD-01M8XZ01TXYGHKHQ04ZW59DYAS). BAORI_DOCKERPROOFS_ROUND set to rest or connector runs one round only, so CI runs
// each round on a runner of its own; the connector round alone is verbose, so a hang shows the proof it stopped in.
// BAORI_SHARD splits the rest round further, by package, over several runners (scripts/checks/shard.mjs).
import { spawnSync } from 'node:child_process'
import process from 'node:process'

import { shardOf, sliceOf } from './checks/shard.mjs'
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
  if (round === 'rest')
    return goTest([...flags, ...sliceOf(packagesBut(options, list), shardOf(env))], options)
  if (round === 'connector') return goTest([...alone(flags, jobs), '-v', ALONE], options)
  if (round) throw new Error(`BAORI_DOCKERPROOFS_ROUND is rest or connector, not ${round}`)
  return inTwoRounds({ goTest, flags, jobs, options, list })
}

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
  return {
    status: rest.status !== 0 ? rest.status : last.status,
    failed: [...rest.failed, ...last.failed],
  }
}
