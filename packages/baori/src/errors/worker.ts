import { BuildError } from './BuildError.js'

/** The catalog entries that checking a built plan raises. */
export const planCodes = [
  'evaluator-stopped',
  'invalid-plan',
  'misplaced-fakes',
  'wait-for-bad-within',
  'wait-for-within-short',
  'wait-for-within-long',
] as const

/** The catalog entries of baori worker. */
export const workerCodes = [
  'fake-nameless-class',
  'fake-function-from-test',
  'fake-after-worker-start',
  'worker-port-taken',
  'worker-host-not-local',
  'worker-plan-mismatch',
  'worker-start-failed',
  'worker-plans-choice',
] as const

export function workerPortTaken(port: number): BuildError {
  return new BuildError(
    'worker-port-taken',
    `The worker cannot listen on port ${String(port)}: something else holds it. Stop that ` +
      'process, or pass another port to startWorker, 0 for a free one.',
  )
}

export function workerHostNotLocal(host: string): BuildError {
  return new BuildError(
    'worker-host-not-local',
    `The worker cannot listen on ${host}: it runs project code for anyone who reaches its port, ` +
      'so it stays on this machine. Use 127.0.0.1, ::1 or localhost.',
  )
}

export function workerPlanMismatch(cls: string, step: string, why: string): BuildError {
  return new BuildError(
    'worker-plan-mismatch',
    `The plan does not fit the flow of ${cls} at ${step}: ${why}. Compile the agent again and ` +
      'start the worker on the new plan.',
  )
}

export function workerPlansChoice(): BuildError {
  return new BuildError(
    'worker-plans-choice',
    'startWorker takes plan or plans, not both and not neither.',
  )
}

export function workerStartFailed(reason: string): BuildError {
  return new BuildError(
    'worker-start-failed',
    `The worker's sealed process could not start: ${reason}. Check that the project's files load ` +
      'without reading or writing anything outside the project, and start the worker again.',
  )
}

export function fakeNamelessClass(kind: string): BuildError {
  return new BuildError(
    'fake-nameless-class',
    `${kind}.fake got a class with no name, and a fake crosses to the worker under the name of ` +
      'its class. Give the class a name.',
  )
}

export function fakeFunctionFromTest(kind: string, name: string): BuildError {
  return new BuildError(
    'fake-function-from-test',
    `${kind}.fake(${name}) answers with a function, which cannot cross from this process to the ` +
      'worker. Register it in a file under app/fakes, or answer with a value here.',
  )
}

export function fakeAfterWorkerStart(): BuildError {
  return new BuildError(
    'fake-after-worker-start',
    'A worker started from this process is running, and it took its fakes when it started. Stop ' +
      'it, change the fakes, and start a new worker.',
  )
}
