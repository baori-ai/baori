/**
 * The fix-it loop for an AI: propose the next release to staging, and stop once the server counts three failed tries
 * in a row. The count lives on the server, so it holds across restarts and for every AI that asks. It blocks only the
 * tools here; a person can still run baori release by hand.
 *
 * The loop fails closed (A-17): with no laptop record of the server, or any answer from the fix-it route but a 200, the
 * count is unknown and nothing is proposed. A try the trust policy refused waits on a person (A-18) and stops the loop
 * too. The cost of a try is shown by try_cost_estimate, which the next step names (A-16).
 */
import type { FixItState } from 'baori/api'

import { releaseCommand } from './handover.js'
import { done, failed, type Args, type ToolDeps } from './tools/define.js'
import { pageOf } from './tools/paging.js'

export const fixItLimit = 3
/** The environment of the fix-it loop; baori/api status reads its count on the same environment. */
export const fixItEnvironment = 'staging'
export const stopSentence = 'Three tries failed. Check it yourself.'
export const unknownSentence = 'Baori cannot read the try count; ask the person.'
export const waitingSentence =
  'Waiting on you: the trust policy refused the last try, so a person must act before another try.'

/** How the fix-it loop stands on an environment, or undefined when the server's count cannot be read. */
export async function fixItOf(
  deps: ToolDeps,
  environment: string,
): Promise<FixItState | undefined> {
  const server = await deps.api.readServerRecord(deps.projectRoot)
  if (server === undefined) return undefined
  try {
    return await deps.api.roadClientFor(server, deps.seams.fetch ?? fetch).fixIt(environment)
  } catch {
    return undefined
  }
}

/** Whether the loop must stop: the count is unknown, a person must act, or three tries failed. */
export const isStopped = (state: FixItState | undefined): boolean =>
  state === undefined || state.waitingOnPerson || state.failedTries >= fixItLimit

/** The one answer shape of fix_propose: a proposal, or a stop that says why and asks the person. */
export function fixAnswer(state: FixItState | undefined): Readonly<Record<string, unknown>> {
  const base = { tool: 'fix_propose', environment: fixItEnvironment, limit: fixItLimit }
  const known = state === undefined ? {} : { failed_tries: state.failedTries }
  const waiting = state?.waitingOnPerson === true
  if (isStopped(state)) {
    const sentence =
      state === undefined ? unknownSentence : waiting ? waitingSentence : stopSentence
    return {
      ...base,
      ...known,
      needs_person: true,
      stopped: true,
      waiting,
      sentence,
      next_step: waiting
        ? 'Ask the person to change the trust policy or release it themselves.'
        : 'Ask the person to check the failed release themselves.',
    }
  }
  const command = releaseCommand(fixItEnvironment, false)
  return {
    ...base,
    ...known,
    command,
    needs_person: false,
    stopped: false,
    waiting: false,
    sentence: 'Fix what failed, then release to staging again.',
    next_step: `Call try_cost_estimate to show what this try costs, then after the fix run: ${command}`,
  }
}

const text = (args: Args, key: string): string | undefined =>
  typeof args[key] === 'string' ? args[key] : undefined

/** project_status: the connection, and the try count or that it cannot be read. */
export async function statusOf(deps: ToolDeps): Promise<ReturnType<typeof done>> {
  const found = await deps.api.status(deps.projectRoot, deps.seams)
  if (found.server === undefined)
    return done({ connected: false, sentence: 'This project is not connected to a server.' })
  const where = `This project is connected to ${found.server.origin}.`
  if (found.fixItCount === undefined)
    return done({
      connected: true,
      server: found.server.origin,
      try_count_known: false,
      sentence: `${where} Baori cannot read the try count.`,
    })
  return done({
    connected: true,
    server: found.server.origin,
    try_count_known: true,
    failed_tries: found.fixItCount,
    waiting_on_person: found.waitingOnPerson === true,
    sentence: where,
  })
}

/** fix_propose. */
export const fixProposal = async (deps: ToolDeps): Promise<ReturnType<typeof done>> =>
  done(fixAnswer(await fixItOf(deps, fixItEnvironment)))

/** fix_try_list: one row per environment asked for. */
export async function triesOf(deps: ToolDeps, args: Args): Promise<ReturnType<typeof done>> {
  const environment = text(args, 'environment') ?? fixItEnvironment
  const state = await fixItOf(deps, environment)
  const row = {
    environment,
    try_count_known: state !== undefined,
    ...(state === undefined
      ? {}
      : { failed_tries: state.failedTries, waiting_on_person: state.waitingOnPerson }),
    limit: fixItLimit,
    stopped: isStopped(state),
  }
  const page = pageOf([row], { list: 'fix_try_list', cursor: text(args, 'cursor') }, 20)
  if (page === undefined) return failed('cursor_invalid', 'That cursor is not from fix_try_list.')
  return done({
    tries: page.items,
    ...(page.next_cursor === undefined ? {} : { next_cursor: page.next_cursor }),
  })
}
