// Runs a plan through a runner seam that takes argument arrays, never a shell string. Captured values fill later
// {{placeholders}} and are never printed; a not-found answer is success where the step allows it.
import { chmodSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname } from 'node:path'

/** The not-found answers of the services the tooling calls. */
const NOT_FOUND =
  /NoSuchEntity|NotFound|ResourceNotFoundException|NoSuchBucket|DBClusterNotFoundFault|DBInstanceNotFound/u

const fill = (text, captures) =>
  text.replaceAll(/\{\{(\w+)\}\}/gu, (whole, name) => captures[name] ?? whole)

const quote = (word) =>
  /^[\w@%+=:,./-]+$/u.test(word) ? word : `'${word.replaceAll("'", `'\\''`)}'`

/** One step as a line a person can read; placeholders stay as they are, so no captured value is shown. */
export const describe = (step) => {
  if (step.argv === undefined) return `# ${step.kind}: ${step.resource}`
  const input = step.stdin === undefined ? '' : ` < ${step.stdin}`
  const output = step.stdoutTo === undefined ? '' : ` > ${step.stdoutTo}`
  return `${step.argv.map(quote).join(' ')}${input}${output}`
}

/** Calls the runner and gives its stdout; a refusal names the resource, a not-found answer is null when allowed. */
export const call = (runner, argv, options = {}) => {
  const { resource = argv.slice(0, 3).join(' '), missingOk = false, ...rest } = options
  const result = runner(argv, rest)
  if (result.status === 0) return result.stdout ?? ''
  const stderr = result.stderr ?? ''
  if (missingOk && NOT_FOUND.test(stderr)) return null
  const reason = stderr.trim().split('\n').at(-1) || `exit ${String(result.status)}`
  throw new Error(`${resource}: ${reason}`)
}

/** Whether a read finds its resource: true, false on a not-found answer, and an error on any other answer. */
export const exists = (runner, argv) =>
  call(runner, argv, { resource: argv.join(' '), missingOk: true }) !== null

/** Writes the env file outside the repository, readable by its owner only. */
const writeEnv = (path, values) => {
  mkdirSync(dirname(path), { recursive: true, mode: 0o700 })
  const lines = Object.entries(values).map(([key, value]) => `${key}=${quote(value)}`)
  writeFileSync(path, `${lines.join('\n')}\n`, { mode: 0o600 })
  chmodSync(path, 0o600)
}

/** Runs one call and gives what it captured, if anything. */
const runOne = (step, { runner, captures }) => {
  const argv = step.argv.map((word) => fill(word, captures))
  const options = {
    resource: step.resource,
    missingOk: step.missingOk === true,
    interactive: step.interactive === true,
  }
  if (step.stdin !== undefined) options.input = fill(step.stdin, captures)
  if (step.cwd !== undefined) options.cwd = step.cwd
  const stdout = call(runner, argv, options)
  if (step.stdoutTo !== undefined && stdout !== null) writeFileSync(step.stdoutTo, stdout)
  return step.capture === undefined || stdout === null ? {} : { [step.capture]: stdout.trim() }
}

/** Runs a step that may fail without stopping the run: a refusal is printed as a warning saying what it leaves. */
const runWarned = (step, deps) => {
  try {
    return runOne(step, deps)
  } catch (error) {
    deps.log(`WARNING: ${error instanceof Error ? error.message : String(error)}. ${step.warning}`)
    return {}
  }
}

/** Waits without a timer, since the runner and the plan are synchronous. */
const pauseFor = (ms) => {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms)
}

const seconds = (ms) => `${String(Math.round(ms / 1000))} s`

/**
 * Runs a step that carries a retry: a refusal matching retry.on is tried again after retry.pauseMs, until
 * retry.deadlineMs has passed, then stops with the last refusal and retry.hint; any other refusal stops at once. The
 * attempts and the total wait are printed.
 */
const runRetried = (step, deps) => {
  const { on, pauseMs, deadlineMs, hint } = step.retry
  const started = deps.now()
  for (let attempt = 1; ; attempt += 1) {
    try {
      const got = runOne(step, deps)
      if (attempt > 1)
        deps.log(
          `${step.resource}: accepted on attempt ${String(attempt)} after ${seconds(deps.now() - started)} of waiting`,
        )
      return got
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error)
      const waited = deps.now() - started
      if (!new RegExp(on, 'u').test(message)) throw error
      if (waited + pauseMs > deadlineMs)
        throw new Error(
          `${message}. Gave up after ${String(attempt)} attempts and ${seconds(waited)} of waiting. ${hint}`,
          { cause: error },
        )
      deps.log(
        `${step.resource}: refused on attempt ${String(attempt)}, trying again in ${seconds(pauseMs)}`,
      )
      deps.sleep(pauseMs)
    }
  }
}

/** Runs every step in order, printing each before it runs; the first refusal stops the run, unless the step carries
 * a warning, which is printed instead, or a retry, which tries it again for a bounded time. now and sleep are the
 * clock and the pause a retry uses, the system's unless a test gives its own. */
export const execute = (steps, { runner, kinds, log, now = Date.now, sleep = pauseFor }) => {
  let captures = {}
  for (const step of steps) {
    log(describe(step))
    if (step.argv !== undefined && step.warning !== undefined)
      captures = { ...captures, ...runWarned(step, { runner, captures, log }) }
    else if (step.argv !== undefined && step.retry !== undefined)
      captures = { ...captures, ...runRetried(step, { runner, captures, log, now, sleep }) }
    else if (step.argv !== undefined)
      captures = { ...captures, ...runOne(step, { runner, captures }) }
    else if (step.kind === 'write-env') {
      const values = Object.fromEntries(
        Object.entries(step.values).map(([k, v]) => [k, fill(v, captures)]),
      )
      writeEnv(step.path, values)
    } else kinds[step.kind](step, runner)
  }
  return captures
}
