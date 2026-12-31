/** One run of a case on a guard: started over its API, then read until it ended, with what it cost. */
import { setTimeout as wait } from 'node:timers/promises'

import type { CaseRun, Observed } from '../../case-test/run-case.js'
import { evalInputRefused, evalRunNotStarted } from '../../errors/make/evals.js'
import { devBearer } from '../dev/dev-key.js'
import { sentenceIn } from '../guard/guard-call.js'

/** How long one run may take on fakes before it counts as an outcome the case does not expect. */
export const caseRunLimitMs = 120_000
/** How long one run may take on real models. */
export const liveRunLimitMs = 900_000
const pollMs = 100
/** What the guard answers a start it refuses for what was asked: any other failure is a fault, never a refusal. */
const refusals = new Set([404, 409, 422])
/** What it answers an input its schema refuses: the case is broken, as no agent ran. */
const badInput = 400
/** The code of a plan it will not run, such as one that needs a key the project has not set: no agent ran either. */
const planRefused = 'plan_refused'

type Ending = 'finished' | 'paused' | 'refused'
const endings: Readonly<Record<string, Ending>> = {
  completed: 'finished',
  waiting: 'paused',
  parked: 'paused',
  held: 'paused',
  failed: 'refused',
  stopped: 'refused',
  skipped: 'refused',
}
const seen = (ending?: Ending, cost?: Observed['cost']): Observed => ({
  finished: ending === 'finished',
  paused: ending === 'paused',
  refused: ending === 'refused',
  ...(cost === undefined ? {} : { cost }),
})

interface RunAnswer {
  readonly run?: { readonly status?: unknown }
  readonly cost?: {
    readonly amount: number
    readonly currency?: string
    readonly unknown?: boolean
  }
}

async function answerOf(url: string, runId: string): Promise<RunAnswer> {
  const read = await fetch(`${url}/api/runs/${encodeURIComponent(runId)}`, { headers: devBearer })
  return (await read.json()) as RunAnswer
}

const costOf = ({ cost }: RunAnswer): Observed['cost'] =>
  cost === undefined || cost.unknown === true
    ? undefined
    : { amount: cost.amount, currency: cost.currency ?? '' }

const refusesPlan = (body: unknown): boolean =>
  typeof body === 'object' && body !== null && 'code' in body && body.code === planRefused

/** Why no run was started, which is never a refusal: a plan or an input the guard will not take, or a fault of it. */
function notStarted({ agent, name = 'under test' }: CaseRun, status: number, body: unknown): Error {
  const why = sentenceIn(body)?.replace(/\.$/u, '')
  return status === badInput
    ? evalInputRefused(agent, name, why === undefined ? '' : `: ${why}`)
    : evalRunNotStarted(
        agent,
        [String(status), ...(why === undefined ? [] : [why])].join(', '),
        refusesPlan(body),
      )
}

/** Starts one run on the guard and waits for where it ends: finished, waiting on a person, or refused. */
export async function runOn(url: string, run: CaseRun, limitMs: number): Promise<Observed> {
  const started = await fetch(`${url}/api/runs`, {
    method: 'POST',
    headers: { ...devBearer, 'content-type': 'application/json' },
    body: JSON.stringify({ agent: run.agent, input: run.input }),
  })
  if (!started.ok) {
    const body: unknown = await started.json().catch(() => undefined)
    if (refusals.has(started.status) && !refusesPlan(body)) return seen('refused')
    throw notStarted(run, started.status, body)
  }
  const { runId } = (await started.json()) as { runId: string }
  for (let waited = 0; waited < limitMs; waited += pollMs) {
    const answer = await answerOf(url, runId)
    const ending = endings[String(answer.run?.status)]
    if (ending !== undefined) return seen(ending, costOf(answer))
    await wait(pollMs)
  }
  return seen()
}
