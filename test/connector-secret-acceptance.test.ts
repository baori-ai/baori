import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import ts from 'typescript'

import { devHeaders, eventsUntil, repo, startDev, stopLeftovers, type Dev } from './cli-harness.js'
import { deskProject, type DeskProject } from './connectors/desk-project.js'
import { create, search, startMcpServer, type McpServer } from './connectors/mcp-server.js'
import { addNotice, packageConnections } from './connectors/fixtures/notice-agent.js'
import { typedFlow as flow } from './connectors/fixtures/typed-flow.js'
import { finished, type StreamEvent } from './worker-harness.js'

const marker = (): string => `marker-${randomUUID()}`
const inFile = marker()
const inProcess = marker()
const inFallback = marker()
const markers = [inFile, inProcess, inFallback]
const printed: string[] = []
const streams: StreamEvent[][] = []
let server: McpServer
let project: DeskProject
let dev: Dev
let api = ''

async function ran(...args: string[]): Promise<string> {
  const { status, text } = await project.baori(...args)
  printed.push(text)
  assert.equal(status, 0, text)
  return text
}

async function play(agent: string, input: object): Promise<StreamEvent[]> {
  const headers = { 'content-type': 'application/json', ...devHeaders }
  const body = JSON.stringify({ agent, input })
  const started = await fetch(api, { method: 'POST', headers, body })
  assert.equal(started.status, 202)
  const { runId } = (await started.json()) as { runId: string }
  const seen = await eventsUntil(`${api}/${runId}/events`, finished)
  streams.push(seen)
  return seen
}

const filesUnder = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))

const sources = (seen: readonly StreamEvent[]): unknown[] =>
  seen
    .filter((event) => event.name === 'connector.called')
    .map(({ value }) => [value?.tool, value?.outcome, value?.source])

before(async () => {
  server = await startMcpServer()
  project = deskProject(server.url, packageConnections(inFallback))
  addNotice(project)
  project.write('.env', `TRACKER_TOKEN=${inFile}\n`)
  project.env.STRIPE_API_KEY = inProcess
  await ran('build')
  await ran('connections:record', 'tracker', 'search-issues', '--input', '{"query":"late parcel"}')
  const tools = [create, { ...search, description: 'Finds issues by their words.\u001b[2K' }]
  server.set({ tools, echoInList: true })
  await ran('connections:accept', 'tracker')
  await ran('build')
  dev = startDev({ cwd: project.root, env: project.env, detached: true })
  await dev.serving()
  api = dev.value(/Run API: (\S+)/u)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  await server.close()
  project.drop()
})

void test('AC-60: with a key set for each package its fake answers, and the run names the fake as the source', async () => {
  const seen = await play('notice', { charge: 'ch_9', channel: 'C0FAKE0001' })
  assert.equal(seen.at(-1)?.outcome, 'completed')
  assert.deepEqual(sources(seen), [
    ['stripe/retrieve-charge', 'executed', 'fake'],
    ['slack/lookup-channel', 'executed', 'fake'],
  ])
  const results = seen.filter((event) => event.type === 'TOOL_CALL_RESULT')
  assert.equal((JSON.parse(String(results[0]?.content)) as { id: string }).id, 'ch_9')
})

void test('AC-48: an answer of Slack with ok false is a stated failure of the step and never an output', async () => {
  const seen = await play('notice', { charge: 'ch_9', channel: 'C0UNKNOWN' })
  assert.notEqual(seen.at(-1)?.outcome, 'completed')
  const failed = seen.find((event) => event.type === 'STEP_FINISHED' && event.status === 'failed')
  assert.match(String(failed?.error), /channel_not_found/u)
  assert.deepEqual(sources(seen), [
    ['stripe/retrieve-charge', 'executed', 'fake'],
    ['slack/lookup-channel', 'failed', undefined],
  ])
  assert.equal(seen.filter((event) => event.type === 'TOOL_CALL_RESULT').length, 1)
})

void test('AC-48: the built input of reply-to-message requires thread_ts, and that of post-message does not', () => {
  const built = JSON.parse(project.read('.baori/tools.json')) as {
    tools: Record<string, { input: { required?: string[] } } | undefined>
  }
  assert.deepEqual(built.tools['slack/reply-to-message']?.input.required, [
    'channel',
    'text',
    'thread_ts',
  ])
  assert.deepEqual(built.tools['slack/post-message']?.input.required, ['channel', 'text'])
})

void test('AC-17: accept on the real guard prints a changed description with its escape character in visible form, on a tool named as marked read and granted', () => {
  const shown = printed.join('\n')
  assert.match(shown, /tracker\/search-issues changed \(marked read, granted to an agent\)/u)
  assert.match(shown, /description is {2}"Finds issues by their words\.\\u001b\[2K/u)
  assert.equal(shown.includes('\u001b'), false)
})

void test('AC-28, INV-1: a server that echoes the token in its tool list and its answers puts no key value in a file under .baori, a printed line or an event', () => {
  assert.ok(server.tokens().includes(`Bearer ${inFile}`))
  const answers = project.read('.baori/pinned/tracker.answers.json')
  assert.match(answers, /Bearer \[TRACKER_TOKEN removed\]/u)
  for (const listed of ['.baori/pinned/tracker.json', '.baori/tools.json']) {
    assert.match(project.read(listed), /Sent Bearer \[TRACKER_TOKEN removed\]/u, listed)
  }
  assert.match(printed.join('\n'), /description is .*Sent Bearer \[TRACKER_TOKEN removed\]/u)
  const files = [...filesUnder(join(project.root, '.baori')), join(project.root, '.env.example')]
  assert.ok(files.length > 8)
  for (const name of ['pinned/tracker.json', 'tools.json', 'connections.json', 'tools.d.ts']) {
    assert.ok(
      files.some((file) => file.endsWith(join('.baori', name))),
      name,
    )
  }
  const texts = [
    ...files.map((file) => [file, readFileSync(file, 'utf8')] as const),
    ['what the commands printed', printed.join('\n')] as const,
    ['what dev printed', dev.lines().join('\n')] as const,
    ['the events', JSON.stringify(streams)] as const,
  ]
  assert.ok(streams.length >= 2)
  for (const [where, text] of texts) {
    for (const value of markers) assert.ok(!text.includes(value), `${where} holds a key value`)
  }
})

function problemsOf(source: string): string[] {
  project.write('Typed.ts', source)
  const files = [join(project.root, 'Typed.ts'), join(project.root, '.baori/tools.d.ts')]
  const program = ts.createProgram(files, {
    strict: true,
    noEmit: true,
    skipLibCheck: true,
    target: ts.ScriptTarget.ES2023,
    module: ts.ModuleKind.NodeNext,
    moduleResolution: ts.ModuleResolutionKind.NodeNext,
    paths: { baori: [join(repo, 'packages/baori/src/index.ts')] },
  })
  return ts
    .getPreEmitDiagnostics(program)
    .map((problem) => ts.flattenDiagnosticMessageText(problem.messageText, ' '))
}

void test('AC-53: a pinned tool, a tool of an API description and a package tool typecheck by name, and an unknown name does not', () => {
  assert.deepEqual(problemsOf(flow('tracker/search-issues', "c.searchIssues.issues[0] ?? ''")), [])
  assert.deepEqual(problemsOf(flow('desk/get-ticket', 'c.getTicket.subject')), [])
  assert.deepEqual(problemsOf(flow('stripe/retrieve-charge', 'c.retrieveCharge.currency')), [])
  const [unknown] = problemsOf(flow('stripe/delete-customer', "''"))
  assert.match(String(unknown), /"stripe\/delete-customer"' is not assignable/u)
  const [wrongField] = problemsOf(flow('slack/lookup-channel', 'c.lookupChannel.ok.missing'))
  assert.match(String(wrongField), /'missing' does not exist/u)
  assert.equal(existsSync(join(project.root, 'app/tools')), false)
})
