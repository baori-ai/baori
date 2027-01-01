import assert from 'node:assert/strict'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { createServer, type Server, type ServerResponse } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { main } from '../src/cli/main.js'
import { storyCommand, storyTemplate } from '../src/cli/story/story-command.js'
import { storyFlagsOf } from '../src/cli/parse-flags.js'
import { keep } from './cli-support.js'

const resolver = createRequire(import.meta.url)
const exampleOf = (name: string): string =>
  readFileSync(resolver.resolve(`@baori/contract/examples/refund/${name}`), 'utf8')
const plan = JSON.parse(exampleOf('plan.json')) as object
const events = exampleOf('events.jsonl').trim().split('\n')

const SLOT = '<script type="application/json" id="baori-story">null</script>'
const TEMPLATE = `<html><body>${SLOT}<script type="module">play()</script></body></html>`
const row = { id: 'run_1', agent: 'refund', state: 'completed', pendingApprovals: 0 }

const folders: string[] = []
const servers: Server[] = []
after(() => {
  for (const folder of folders) rmSync(folder, { recursive: true, force: true })
  for (const server of servers) server.close()
})

const scratch = (): string => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-story-'))
  folders.push(folder)
  return folder
}

interface Guard {
  readonly mode?: string
  readonly rows?: readonly object[]
  readonly broken?: boolean
  readonly stream?: readonly string[]
}

const answerOf = (path: string, { mode, rows }: Required<Pick<Guard, 'mode' | 'rows'>>) => {
  const answers: Readonly<Record<string, object>> = {
    '/api/agents': { agents: [], mode },
    '/api/runs': { runs: rows },
    '/api/runs/run_1': { run: row, plan },
  }
  return answers[path]
}

const streamTo = (response: ServerResponse, stream: readonly string[]): void => {
  response.writeHead(200, { 'content-type': 'text/event-stream' })
  for (const line of stream) response.write(`id: 1\ndata: ${line}\n\n`)
}

/** A guard on a port, answering what baori story reads, and keeping the stream open as it does. */
const guardOn = async ({
  mode = 'fakes',
  rows = [row],
  broken = false,
  stream = events,
}: Guard = {}) => {
  const server = createServer((request, response) => {
    const path = request.url ?? ''
    if (!broken && path.startsWith('/api/runs/run_1/events')) {
      streamTo(response, stream)
      return
    }
    const body = broken ? undefined : answerOf(path, { mode, rows })
    response.writeHead(body === undefined ? 500 : 200, { 'content-type': 'application/json' })
    response.end(JSON.stringify(body ?? {}))
  })
  servers.push(server)
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const address = server.address()
  assert.ok(address !== null && typeof address === 'object')
  return `http://127.0.0.1:${String(address.port)}/`
}

const slotOf = (html: string) =>
  JSON.parse(/id="baori-story">([\s\S]*?)<\/script>/.exec(html)?.[1] ?? 'null') as {
    readonly version: number
    readonly agent: string
    readonly events: readonly { readonly type: string }[]
  }

void test('AC-7: baori story writes the run as a story file and says where', async () => {
  const cwd = scratch()
  const io = keep(cwd)
  const url = await guardOn()
  assert.equal(await storyCommand({ run: 'run_1', url }, io, () => TEMPLATE), 0)
  const file = join(cwd, 'refund-story-run_1.html')
  const story = slotOf(readFileSync(file, 'utf8'))
  assert.equal(story.version, 1)
  assert.equal(story.agent, 'refund')
  assert.equal(story.events.length, events.length)
  assert.equal(story.events.at(-1)?.type, 'RUN_FINISHED')
  assert.match(
    io.lines[0] ?? '',
    /^Wrote .*refund-story-run_1\.html: the story of run run_1, \d+ KB\. It opens offline with a double-click\.$/,
  )
  const out = join(cwd, 'shared', 'the-refund.html')
  mkdirSync(join(cwd, 'shared'))
  await storyCommand({ run: 'run_1', url, out: 'shared/the-refund.html' }, io, () => TEMPLATE)
  assert.ok(existsSync(out))
})

void test('AC-8: baori story stops with one sentence and writes nothing', async () => {
  const cwd = scratch()
  const cases: readonly [string[], RegExp][] = [
    [['story', 'run_1'], /baori story needs --url\. Run baori story <run>/],
    [['story', '--url', 'http://x'], /needs the run's id/],
    [['story', 'run_1', 'run_2', '--url', 'http://x'], /takes one run, not run_2/],
    [['story', 'run_1', '--url', 'http://x', '--fast'], /has no flag --fast/],
    [
      ['story', 'run_1', '--url', 'http://127.0.0.1:9'],
      /Nothing answers at http:\/\/127\.0\.0\.1:9/,
    ],
    [['story', 'run_1', '--url', await guardOn({ broken: true })], /Nothing answers at/],
    [['story', 'run_1', '--url', await guardOn({ mode: 'live' })], /runs in live mode/],
    [['story', 'run_2', '--url', await guardOn()], /The guard has no run run_2/],
    [
      ['story', 'run_1', '--url', await guardOn({ rows: [{ ...row, state: 'running' }] })],
      /Run run_1 is running, not ended/,
    ],
    [
      ['story', 'run_1', '--url', await guardOn({ rows: [{ ...row, pendingApprovals: 1 }] })],
      /Run run_1 is completed, not ended/,
    ],
  ]
  for (const [args, said] of cases) {
    const io = keep(cwd)
    const attempt = (): Promise<number> =>
      Promise.resolve().then(() => storyCommand(storyFlagsOf(args.slice(1)), io, () => TEMPLATE))
    const code = await attempt().catch((error: unknown) => {
      io.err((error as Error).message)
      return 1
    })
    assert.equal(code, 1, args.join(' '))
    assert.match(io.errors.join('\n'), said)
  }
  assert.ok(!existsSync(join(cwd, 'refund-story-run_1.html')))
})

void test('AC-29: baori story refuses a run that called a real model and writes no file', async () => {
  const cwd = scratch()
  const attempt = JSON.stringify({
    ...(JSON.parse(events[1] ?? '{}') as object),
    type: 'CUSTOM',
    name: 'model.attempt',
    value: { step: { path: 'classify' } },
  })
  const guards = [
    await guardOn({ rows: [{ ...row, cost: { amount: 0.1, tokens: 9, called: true } }] }),
    await guardOn({ stream: [events[0] ?? '', attempt, ...events.slice(1)] }),
  ]
  for (const url of guards) {
    const io = keep(cwd)
    assert.equal(await main(['story', 'run_1', '--url', url], io), 1)
    assert.match(
      io.errors.join('\n'),
      /This run called a real model, so it is not saved as a story\. Run it on fakes to save one\./,
    )
  }
  assert.deepEqual(readdirSync(cwd), [])
})

void test('AC-8: baori story names the build when the view has no story template', () => {
  const bundle = scratch()
  assert.throws(() => storyTemplate(() => undefined), /Run npm run build, then baori story again/)
  assert.throws(() => storyTemplate(() => bundle), /no story template/)
  mkdirSync(join(bundle, 'assets'))
  writeFileSync(join(bundle, 'assets', 'story.html'), '<html></html>')
  assert.throws(() => storyTemplate(() => bundle), /no story template/)
  writeFileSync(join(bundle, 'assets', 'story.html'), TEMPLATE)
  assert.equal(
    storyTemplate(() => bundle),
    TEMPLATE,
  )
  assert.ok(storyTemplate().includes(SLOT), 'the built view holds the template')
})

void test('baori story is a command, and its errors come back through main', async () => {
  const io = keep(scratch())
  assert.equal(await main(['story', 'run_1'], io), 1)
  assert.match(io.errors[0] ?? '', /needs --url/)
})
