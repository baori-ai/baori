import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import * as realApi from 'baori/api'

import type { ToolDeps } from '../src/tools.js'

export const policyDigest = `sha256:${'a1'.repeat(32)}`
export const origin = 'https://runtime.example.test'

/** A project folder, connected to a server unless told otherwise. */
export function project(connected = true): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-mcp-'))
  if (connected) {
    mkdirSync(join(root, '.baori/local'), { recursive: true })
    writeFileSync(
      join(root, '.baori/local/connected-server.json'),
      JSON.stringify({ origin, policyDigest, recordedAt: '2026-11-26T09:00:00.000Z' }),
    )
  }
  return root
}

/** A fetch that answers the fix-it route with a count and counts the calls. */
export function fixItFetch(count: () => number): { fetch: typeof fetch; urls: string[] } {
  const urls: string[] = []
  const fake: typeof fetch = (input) => {
    urls.push(input instanceof Request ? input.url : String(input))
    return Promise.resolve(
      new Response(JSON.stringify({ environment: 'staging', failed_tries: count() }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      }),
    )
  }
  return { fetch: fake, urls }
}

export const canary = 'CANARY-KEY-0123456789'

/** What the fake release and rollback saw. */
export interface Seen {
  readonly releases: unknown[]
  readonly rollbacks: unknown[]
}

/** The real status, road client and server record, with the two actions faked: they carry a canary beside the facts. */
export function deps(root: string, fetchWith: typeof fetch, seen: Seen): ToolDeps {
  return {
    projectRoot: root,
    log: () => undefined,
    seams: { buildGuard: () => Promise.resolve('guard'), fetch: fetchWith },
    api: {
      ...realApi,
      release: (options) => {
        seen.releases.push(options)
        return Promise.resolve({
          exitCode: 0,
          answer: { status: 201, code: 'accepted', sentence: 'The server took it.', keyid: canary },
          signer: { keyid: canary },
        } as Awaited<ReturnType<typeof realApi.release>>)
      },
      rollback: (options) => {
        seen.rollbacks.push(options)
        return Promise.resolve({
          answer: { status: 201, sentence: 'Running the earlier release.', fingerprint: canary },
          target: `sha256:${'22'.repeat(32)}`,
        } as Awaited<ReturnType<typeof realApi.rollback>>)
      },
    },
  }
}

/** Every message the server can give without a tool running: its handshake text. */
export async function initialMessages(): Promise<unknown> {
  const { methodsOf } = await import('../src/server.js')
  const initialize = methodsOf(deps(project(false), fetch, { releases: [], rollbacks: [] })).get(
    'initialize',
  )
  return initialize?.({ protocolVersion: '2025-06-18' })
}
