/**
 * How the keyless client reaches Sigstore: one budget of 30 seconds for every call of one signing, a timeout on each
 * try, and two retries with backoff after a connect error, a timeout or a 5xx. A 4xx is an answer, never retried.
 * When the tries run out, the client says Sigstore is unreachable, the one case a test release may fall back on.
 */

/** What the client calls through: fetch, the clock in milliseconds and a pause; a test gives its own. */
export interface SigstoreNet {
  readonly fetch: typeof fetch
  readonly now: () => number
  readonly sleep: (ms: number) => Promise<void>
}

/** The time one signing may spend on Sigstore, retries included. */
export const sigstoreBudgetMs = 30_000

const backoffMs = [1_000, 2_000] as const
const perTryMs = 10_000

/** Sigstore could not be reached within the budget; reason says how, without a token or a key. */
export class SigstoreUnreachable extends Error {
  readonly reason: string
  constructor(reason: string) {
    super(`Sigstore is unreachable: ${reason}.`)
    this.name = 'SigstoreUnreachable'
    this.reason = reason
  }
}

/** The moment one signing's Sigstore calls must be done by. */
export interface Budget {
  readonly deadline: number
}

/** One Sigstore service as the client calls it: through the net, within the budget, at the base URL. */
export interface SigstoreLine {
  readonly net: SigstoreNet
  readonly budget: Budget
  readonly base: string
}

/** One HTTP request: the absolute URL and its init. */
export interface SigstoreRequest {
  readonly url: string
  readonly init: RequestInit
}

/** A budget of 30 seconds from now. */
export function budgetFrom(net: SigstoreNet): Budget {
  return { deadline: net.now() + sigstoreBudgetMs }
}

const timedOut = (error: unknown): boolean =>
  error instanceof Error && (error.name === 'TimeoutError' || error.name === 'AbortError')

const pauseFits = (net: SigstoreNet, budget: Budget, attempt: number): number | undefined => {
  if (attempt === 0) return 0
  const pause = backoffMs[attempt - 1] ?? 0
  return net.now() + pause < budget.deadline ? pause : undefined
}

/** One call to a Sigstore service: the first answer below 500, or SigstoreUnreachable after the retries. */
export async function sigstoreCall(
  line: SigstoreLine,
  service: string,
  { url, init }: SigstoreRequest,
): Promise<Response> {
  const { net, budget } = line
  let reason = `${service} was not reached within 30 seconds`
  for (let attempt = 0; attempt <= backoffMs.length; attempt += 1) {
    const pause = pauseFits(net, budget, attempt)
    if (pause === undefined) break
    if (pause > 0) await net.sleep(pause)
    const left = budget.deadline - net.now()
    if (left <= 0) break
    try {
      const signal = AbortSignal.timeout(Math.min(left, perTryMs))
      const response = await net.fetch(url, { ...init, signal })
      if (response.status < 500) return response
      reason = `${service} answered ${String(response.status)}`
    } catch (error) {
      reason = `${service} ${timedOut(error) ? 'timed out' : 'could not be reached'}`
    }
  }
  throw new SigstoreUnreachable(reason)
}

/** The real net: global fetch, the wall clock and a timer. */
export function realNet(fetcher: typeof fetch = fetch): SigstoreNet {
  return {
    fetch: fetcher,
    now: () => Date.now(),
    sleep: (ms) =>
      new Promise((done) => {
        setTimeout(done, ms)
      }),
  }
}
