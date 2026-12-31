import { BuildError } from '../BuildError.js'

/** The catalog entries of the eval cases, their scores and the capture of a failed run. */
export const evalCodes = [
  'eval-case-broken',
  'eval-scores-broken',
  'eval-folder-outside',
  'eval-unknown-agent',
  'eval-no-limit',
  'eval-not-confirmed',
  'eval-run-not-started',
  'eval-input-refused',
  'capture-refused',
] as const

export function evalCaseBroken(file: string, why: string): BuildError {
  return new BuildError(
    'eval-case-broken',
    `The eval case ${file} cannot be used: ${why} Correct the file, or write a new one with baori make:eval.`,
  )
}

export function evalScoresBroken(file: string, why: string): BuildError {
  return new BuildError(
    'eval-scores-broken',
    `The scores in ${file} cannot be read: ${why}. Restore the file from git, or remove it and measure again with baori test --evals --live.`,
  )
}

export function evalFolderOutside(agent: string, folder: string): BuildError {
  return new BuildError(
    'eval-folder-outside',
    `evals.cases of ${agent} names ${folder}, which is no folder inside this project. Name one such as evals/${agent}.`,
  )
}

export function evalUnknownAgent(agent: string, known: readonly string[]): BuildError {
  return new BuildError(
    'eval-unknown-agent',
    `This project has no agent ${agent}. Its agents are ${known.join(', ')}. Name one of them.`,
  )
}

export function evalNoLimit(agent: string): BuildError {
  return new BuildError(
    'eval-no-limit',
    `${agent} has no budget.run.money in agent.yaml, so nothing would cap what its evals spend, and none was run. Set the most one run may cost, then try again.`,
  )
}

export function evalNotConfirmed(): BuildError {
  return new BuildError(
    'eval-not-confirmed',
    'Nobody agreed to spend on the real models, so nothing was run. Answer yes at the terminal, or pass --yes where there is none.',
  )
}

export function evalRunNotStarted(agent: string, said: string, setUp = false): BuildError {
  const next = setUp
    ? 'Correct what it names, then try again.'
    : 'Try again once the guard answers.'
  return new BuildError(
    'eval-run-not-started',
    `The guard could not start a run of ${agent}: it answered ${said}. That is no refusal by the agent, so nothing was scored. ${next}`,
  )
}

export function evalInputRefused(agent: string, name: string, said: string): BuildError {
  return new BuildError(
    'eval-input-refused',
    `The case ${name} cannot run: its input is not one ${agent} takes${said}. The agent never ran, so that is no refusal and nothing was scored. Correct the input of the case.`,
  )
}

export function captureRefused(run: string, why: string, next: string): BuildError {
  return new BuildError(
    'capture-refused',
    `Run ${run} ${why}, so no case was written and nothing was changed. ${next}`,
  )
}
