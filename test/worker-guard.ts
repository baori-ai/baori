import { spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { resolve } from '@baori/stream-client'

import { devKey } from '../packages/contract/src/index.js'
import { addressIn, buildGuard } from '../packages/baori/dist/cli/guard-process.js'

const waitLimitMs = 60_000
const keyed = { authorization: `Bearer ${devKey}` }
const headers = { 'content-type': 'application/json', ...keyed }

/** One event of the stream, as far as the tests read it. */
export type StreamEvent = Readonly<Record<string, unknown>> & {
  readonly type: string
  readonly seq: number
  readonly name?: string
  readonly value?: Readonly<Record<string, unknown>>
}

/** What a test waits to see on a stream. */
export type Until = (seen: readonly StreamEvent[]) => boolean

const guardFolder = mkdtempSync(join(tmpdir(), 'baori-guard-'))
const guardBinary = join(guardFolder, 'guard')
let built: Promise<unknown> | undefined

const buildOnce = (): Promise<unknown> => (built ??= buildGuard({ scratch: guardFolder }))

/** A running guard over one plan folder. */
export interface Guard {
  readonly url: string
  readonly stop: () => Promise<void>
  readonly start: (agent: string, input: unknown) => Promise<string>
  readonly events: (runId: string, until: Until) => Promise<StreamEvent[]>
  readonly post: (path: string, body: unknown) => Promise<{ status: number; json: unknown }>
  readonly get: (path: string) => Promise<unknown>
  readonly log: () => string
  readonly store: string
}

function serving(guard: ChildProcess, heard: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    let said = ''
    guard.stderr?.setEncoding('utf8')
    guard.stderr?.on('data', (chunk: string) => {
      said += chunk
      heard.push(chunk)
      const address = addressIn(said)
      if (address !== undefined) resolve(`http://${address}`)
    })
    guard.once('exit', (code) => {
      reject(new Error(`the guard stopped with ${String(code)} before serving: ${said}`))
    })
  })
}

function eventsOf(text: string): StreamEvent[] {
  return text
    .split('\n')
    .filter((line) => line.startsWith('data: '))
    .map((line) => JSON.parse(line.slice('data: '.length)) as StreamEvent)
}

/** Gives each event whole, as a client does: one carrying a reference is fetched from its href. */
async function whole(origin: string, seen: readonly StreamEvent[]): Promise<StreamEvent[]> {
  const fetcher = (href: string): Promise<Response> => fetch(origin + href, { headers: keyed })
  return Promise.all(seen.map(async (event) => (await resolve(event, fetcher)) as StreamEvent))
}

/** Follows the stream until the test has seen what it waits for, with a deadline and no sleep. */
async function followEvents(url: string, until: Until): Promise<StreamEvent[]> {
  const stopping = new AbortController()
  const limit = AbortSignal.any([stopping.signal, AbortSignal.timeout(waitLimitMs)])
  const response = await fetch(url, { signal: limit, headers: keyed })
  const reader = response.body?.pipeThrough(new TextDecoderStream()).getReader()
  let text = ''
  for (;;) {
    const part = await reader?.read()
    text += part?.value ?? ''
    const seen = eventsOf(text.slice(0, text.lastIndexOf('\n\n') + 1))
    if (until(seen) || part === undefined || part.done) {
      stopping.abort()
      return whole(new URL(url).origin, seen)
    }
  }
}

function stopping(guard: ChildProcess, plans: string): () => Promise<void> {
  return () =>
    new Promise((resolve) => {
      guard.once('exit', () => {
        rmSync(plans, { recursive: true, force: true })
        resolve()
      })
      guard.kill('SIGTERM')
    })
}

/** Routes every plan of the folder on http, in a file beside it, as the build would from entries/. */
function routesFor(plans: string): string {
  const routes = readdirSync(plans)
    .filter((name) => name.endsWith('.json') && !name.startsWith('.'))
    .map((name) => name.slice(0, -5))
    .sort()
    .map((agent) => ({
      kind: 'http',
      address: `/t/${agent}`,
      agent,
      file: 'entries/tests.ts',
      auth: { kind: 'api-key' },
      public: false,
    }))
  const file = `${plans}.entries.json`
  writeFileSync(file, JSON.stringify({ entries: 1, routes }))
  return file
}

/**
 * Builds the guard fresh and serves one folder of plans on a free port, from the project folder, on
 * its own embedded store beside the plans, so no two guards share a store file.
 */
export async function startGuard(plans: string, workerUrl: string, cwd?: string): Promise<Guard> {
  await buildOnce()
  const args = ['serve', '--mode', 'fakes', '--addr', '127.0.0.1:0']
  const store = join(plans, 'storage', 'baori.db')
  const places = ['--plans', plans, '--entries', routesFor(plans), '--keys', '', '--store', store]
  const guard = spawn(guardBinary, [...args, ...places, '--worker', workerUrl], {
    cwd,
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const heard: string[] = []
  const url = await serving(guard, heard)
  const post = async (path: string, body: unknown): Promise<{ status: number; json: unknown }> => {
    const answer = await fetch(url + path, { method: 'POST', headers, body: JSON.stringify(body) })
    return { status: answer.status, json: await answer.json() }
  }
  return {
    url,
    post,
    get: async (path) => (await fetch(url + path, { headers: keyed })).json() as Promise<unknown>,
    start: async (agent, input) => {
      const { json } = await post('/api/runs', { agent, input })
      return (json as { runId: string }).runId
    },
    events: (runId, until) => followEvents(`${url}/api/runs/${runId}/events`, until),
    stop: stopping(guard, plans),
    log: () => heard.join(''),
    store,
  }
}
