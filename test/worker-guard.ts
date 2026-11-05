import { execFile, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const run = promisify(execFile)
const runtime = join(dirname(fileURLToPath(import.meta.url)), '..', 'runtime')
const waitLimitMs = 60_000
const headers = { 'content-type': 'application/json' }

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

const buildGuard = (): Promise<unknown> =>
  (built ??= run('go', ['build', '-o', guardBinary, './cmd/guard'], { cwd: runtime }))

/** A running guard over one plan folder. */
export interface Guard {
  readonly url: string
  readonly stop: () => Promise<void>
  readonly start: (agent: string, input: unknown) => Promise<string>
  readonly events: (runId: string, until: Until) => Promise<StreamEvent[]>
  readonly post: (path: string, body: unknown) => Promise<{ status: number; json: unknown }>
  readonly get: (path: string) => Promise<unknown>
}

function serving(guard: ChildProcess): Promise<string> {
  return new Promise((resolve, reject) => {
    let said = ''
    guard.stderr?.setEncoding('utf8')
    guard.stderr?.on('data', (chunk: string) => {
      said += chunk
      const address = /addr=(\S+)/.exec(said)?.[1]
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

/** Follows the stream until the test has seen what it waits for, with a deadline and no sleep. */
async function followEvents(url: string, until: Until): Promise<StreamEvent[]> {
  const stopping = new AbortController()
  const limit = AbortSignal.any([stopping.signal, AbortSignal.timeout(waitLimitMs)])
  const response = await fetch(url, { signal: limit })
  const reader = response.body?.pipeThrough(new TextDecoderStream()).getReader()
  let text = ''
  for (;;) {
    const part = await reader?.read()
    text += part?.value ?? ''
    const seen = eventsOf(text.slice(0, text.lastIndexOf('\n\n') + 1))
    if (until(seen) || part === undefined || part.done) {
      stopping.abort()
      return seen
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

/** Builds the guard fresh and serves one folder of plans on a free port. */
export async function startGuard(plans: string, workerUrl: string): Promise<Guard> {
  await buildGuard()
  const args = ['serve', '--mode', 'fakes', '--addr', '127.0.0.1:0']
  const guard = spawn(guardBinary, [...args, '--plans', plans, '--worker', workerUrl], {
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const url = await serving(guard)
  const post = async (path: string, body: unknown): Promise<{ status: number; json: unknown }> => {
    const answer = await fetch(url + path, { method: 'POST', headers, body: JSON.stringify(body) })
    return { status: answer.status, json: await answer.json() }
  }
  return {
    url,
    post,
    get: async (path) => (await fetch(url + path)).json() as Promise<unknown>,
    start: async (agent, input) => {
      const { json } = await post('/api/runs', { agent, input })
      return (json as { runId: string }).runId
    },
    events: (runId, until) => followEvents(`${url}/api/runs/${runId}/events`, until),
    stop: stopping(guard, plans),
  }
}
