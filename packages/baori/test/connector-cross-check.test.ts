import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { compileAgent } from '../src/index.js'
import { create, listed, search, trackerProject, type Ran } from './connectors/support.js'
import { createStep, searchStep, writeTicket, type Ticket } from './connectors/ticket.js'

const manifest = 'app/agents/ticket/agent.yaml'

async function built(ticket: Ticket, body?: (root: string, ran: Ran) => void): Promise<Ran> {
  const project = trackerProject(`, read: ['search-issues']`)
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    writeTicket(project.root, ticket)
    const ran = await project.build()
    body?.(project.root, ran)
    return ran
  } finally {
    project.drop()
  }
}

void test('a granted connector tool compiles to a step that carries its name, connection, access, hosts and schemas', async () => {
  await built(
    {
      tools: ['tracker/search-issues: read', 'tracker/create-issue: write'],
      connections: ['tracker:read', 'tracker:write'],
      steps: searchStep + createStep,
    },
    (root, { code, err }) => {
      assert.equal(code, 0, err)
      const plan = JSON.parse(readFileSync(join(root, '.baori/plans/ticket.json'), 'utf8')) as Plan
      const [found, made] = plan.steps
      assert.ok(found.kind === 'tool' && made?.kind === 'tool')
      assert.equal(found.tool, 'tracker/search-issues')
      assert.deepEqual(
        [found.id, found.connection, found.access, found.hosts],
        ['searchIssues', 'tracker', 'read', ['mcp.tracker.example']],
      )
      assert.deepEqual(found.input, search.inputSchema)
      assert.deepEqual(found.output, search.outputSchema)
      assert.deepEqual([made.tool, made.access], ['tracker/create-issue', 'write'])
      assert.deepEqual(made.reads, ['input.title'])
    },
  )
})

void test('a compile outside baori build takes the connector tools from the committed pin', async () => {
  const project = trackerProject()
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    const tools = ['tracker/create-issue: write']
    writeTicket(project.root, { tools, connections: ['tracker:write'], steps: createStep })
    await project.build()
    const plan = await compileAgent({ root: project.root, agent: 'ticket' })
    assert.equal(plan.steps[0].kind === 'tool' && plan.steps[0].tool, 'tracker/create-issue')
    assert.equal(project.fake.seen().length, 1)
  } finally {
    project.drop()
  }
})

void test('AC-19: an agent calling a connector tool with no grant line stops the build', async () => {
  const { code, err } = await built({ tools: [], connections: ['tracker:read'], steps: searchStep })
  assert.equal(code, 1)
  assert.equal(
    err,
    'ticket uses the connector tool tracker/search-issues of connection tracker, but ' +
      `${manifest} does not grant it. Add tracker/search-issues: read under tools: and ` +
      'tracker:read under connections:',
  )
})

void test('AC-19: a connector tool granted read but used as a write stops the build', async () => {
  const { code, err } = await built({
    tools: ['tracker/create-issue: read'],
    connections: ['tracker:write'],
    steps: createStep,
  })
  assert.equal(code, 1)
  assert.equal(
    err,
    `${manifest} grants ticket the connector tool tracker/create-issue as read, but it is a ` +
      'write: connection tracker does not mark it read. Grant it as write, or mark it read in ' +
      'config/connections.ts when it only reads.',
  )
})

void test('a grant cannot widen a connector tool marked read into a write', async () => {
  const { code, err } = await built({
    tools: ['tracker/search-issues: write'],
    connections: ['tracker:read'],
    steps: searchStep,
  })
  assert.equal(code, 1)
  assert.match(err, /as write, but connection tracker marks it read, and a grant cannot widen/)
})

void test('AC-19: a grant naming a tool absent from the pin stops the build', async () => {
  const { code, err } = await built({
    tools: ['tracker/search-issues: read', 'tracker/close-issue: write'],
    connections: ['tracker:read'],
    steps: searchStep,
  })
  assert.equal(code, 1)
  assert.equal(
    err,
    `${manifest} grants ticket the tool tracker/close-issue, but connection tracker has ` +
      'tracker/create-issue, tracker/search-issues, and none of that name. If the server ' +
      'dropped or renamed the tool, it is gone from the pinned list: remove the line under ' +
      'tools:, or fix the name.',
  )
})

void test('a connector tool whose connection the agent does not grant at its access stops the build', async () => {
  const { code, err } = await built({
    tools: ['tracker/create-issue: write'],
    connections: ['tracker:read'],
    steps: createStep,
  })
  assert.equal(code, 1)
  assert.match(err, /^ticket uses the tool tracker\/create-issue, which needs tracker:write/)
})

void test('AC-57: an accepted change that removes a granted tool stops the next build on the cross-check', async () => {
  const project = trackerProject()
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    const tools = ['tracker/create-issue: write']
    writeTicket(project.root, { tools, connections: ['tracker:write'], steps: createStep })
    assert.equal((await project.build()).code, 0)
    project.fake.answers({ 'list tracker': listed(search) })
    const accepted = await project.run('connections:accept', 'tracker')
    assert.match(accepted.out, /^tracker\/create-issue removed \(granted to an agent\)$/m)
    const { code, err } = await project.build()
    assert.equal(code, 1)
    assert.match(
      err,
      /^app\/agents\/ticket\/agent\.yaml grants ticket the tool tracker\/create-issue, but connection tracker has tracker\/search-issues, and none of that name\./,
    )
  } finally {
    project.drop()
  }
})
