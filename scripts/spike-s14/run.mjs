// Where a run of spike S14 happens and what its record says: on the machine itself, as in CI, or in the OrbStack machine
// of a laptop.
import { join } from 'node:path'

const RECORDS = join(import.meta.dirname, '..', '..', 'docker', 'runtime', 'spike-s14')

/** The record of a run: its own file for each architecture when it ran on the machine itself. */
export const recordOf = (onItself, cpu) =>
  join(RECORDS, onItself ? `result-${cpu === 'x64' ? 'x86_64' : cpu}.json` : 'result.json')

/** The address of the GitHub run this is a part of, or undefined outside one. */
export const runOf = ({ GITHUB_SERVER_URL: server, GITHUB_REPOSITORY: repository, ...env }) =>
  env.GITHUB_RUN_ID === undefined
    ? undefined
    : `${server}/${repository}/actions/runs/${env.GITHUB_RUN_ID}/attempts/${env.GITHUB_RUN_ATTEMPT ?? '1'}`

/** The command that asks runsc its version where the engine runs: on this machine, or in the OrbStack machine. */
export const versionCommand = (onItself, name) =>
  onItself ? ['runsc', ['--version']] : ['ssh', [`${name}@orb`, 'runsc', '--version']]

/**
 * The verdict: pass only when the sandbox landed on gVisor and every probe held. An engine without runsc or a run on
 * runc is fail-closed.
 */
export const verdict = (engine, ran) => {
  if (engine.runtime !== 'runsc' || (ran.landed !== undefined && ran.landed !== 'runsc'))
    return 'fail-closed'
  return ran.passed && ran.landed === 'runsc' ? 'pass' : 'fail'
}

/** The record of one run, with the run it is part of and the machine the script ran on. */
export const recorded = (found, env, ranFrom) => {
  const run = runOf(env)
  return {
    spike: 'S14',
    ran_at: new Date().toISOString(),
    ...found,
    ...(run === undefined ? {} : { run }),
    ran_from: ranFrom,
  }
}
