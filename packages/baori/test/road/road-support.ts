import type { ServerRecord } from '../../src/seams/road.js'

/** The runtime the fake road talks to, and the digest of the policy it was sent. */
export const origin = 'https://runtime.example.test'
export const policyDigest = `sha256:${'a1'.repeat(32)}`
export const otherDigest = `sha256:${'b2'.repeat(32)}`

export const serverOf = (digest = policyDigest): ServerRecord => ({
  origin,
  policyDigest: digest,
  recordedAt: '2026-11-26T09:00:00.000Z',
})

/** One request that reached the fake network, kept in the network log. */
export interface Logged {
  readonly method: string
  readonly url: string
  readonly headers: Readonly<Record<string, string>>
  readonly body: string | Uint8Array | undefined
  readonly redirect: unknown
  readonly hasTimeout: boolean
}

/** What the fake server answers: a status, a JSON body and the headers it sends. */
export interface Reply {
  readonly status: number
  readonly body?: unknown
  readonly headers?: Record<string, string>
}

const loggedOf = (input: Parameters<typeof fetch>[0], init: RequestInit | undefined): Logged => ({
  method: init?.method ?? 'GET',
  url: input instanceof Request ? input.url : String(input),
  headers: (init?.headers ?? {}) as Record<string, string>,
  body: init?.body as Logged['body'],
  redirect: init?.redirect,
  hasTimeout: init?.signal instanceof AbortSignal,
})

/** A fetch over a fake network: every request is logged, and `answer` gives the reply for each. */
export function fakeNetwork(answer: (request: Logged) => Reply | Error): {
  readonly fetch: typeof globalThis.fetch
  readonly log: Logged[]
} {
  const log: Logged[] = []
  const send: typeof globalThis.fetch = (input, init) => {
    const request = loggedOf(input, init)
    log.push(request)
    const reply = answer(request)
    if (reply instanceof Error) return Promise.reject(reply)
    return Promise.resolve(
      new Response(reply.body === undefined ? '{}' : JSON.stringify(reply.body), {
        status: reply.status,
        headers: { 'content-type': 'application/json', ...reply.headers },
      }),
    )
  }
  return { fetch: send, log }
}
