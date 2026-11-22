import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { compile, refuses } from './__fixtures__/compile.js'
import { create, listed, search, trackerProject, type Ran } from './connectors/support.js'
import { createStep, searchStep, writeTicket, type Ticket } from './connectors/ticket.js'

const both = {
  tools: ['tracker/search-issues: read', 'tracker/create-issue: write'],
  connections: ['tracker:read', 'tracker:write'],
}

/** Builds a tracker project's ticket agent and gives the run and its plan, when it built. */
async function built(ticket: Ticket): Promise<{ ran: Ran; plan?: Plan }> {
  const project = trackerProject(`, read: ['search-issues']`)
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    writeTicket(project.root, ticket)
    const ran = await project.build()
    if (ran.code !== 0) return { ran }
    const plan = JSON.parse(
      readFileSync(join(project.root, '.baori/plans/ticket.json'), 'utf8'),
    ) as Plan
    return { ran, plan }
  } finally {
    project.drop()
  }
}

const loopOver = (name: string, kind = 'each'): string =>
  searchStep +
  (kind === 'each'
    ? `.each('found', tool('${name}'), () => [step(tool('tracker/create-issue'))])`
    : `.reduce('found', tool('${name}'), 0, () => [step(tool('tracker/create-issue'))])`)

void test('AC-5: a loop over a connector read tool compiles to a loop step that names the tool and no list path', async () => {
  for (const kind of ['each', 'reduce']) {
    const { ran, plan } = await built({ ...both, steps: loopOver('tracker/search-issues', kind) })
    assert.equal(ran.code, 0, ran.err)
    const [, loop] = plan?.steps ?? []
    assert.ok(loop?.kind === 'each' || loop?.kind === 'reduce')
    assert.equal(loop.kind, kind)
    assert.equal(loop.tool, 'tracker/search-issues')
    assert.equal(loop.reads, undefined)
    assert.match(loop.title ?? '', /search issues/)
  }
})

void test('AC-5: a loop over a write tool, or over a tool agent.yaml does not grant, stops the build', async () => {
  const write = await built({ ...both, steps: loopOver('tracker/create-issue') })
  assert.notEqual(write.ran.code, 0)
  assert.match(
    write.ran.err + write.ran.out,
    /tracker\/create-issue writes, and a loop reads its items only from a read tool/,
  )
  const ungranted = await built({
    tools: ['tracker/create-issue: write'],
    connections: ['tracker:write'],
    steps: `${createStep}.as('first').each('found', tool('tracker/search-issues'), () => [step(tool('tracker/create-issue'))])`,
  })
  assert.notEqual(ungranted.ran.code, 0)
  assert.match(
    ungranted.ran.err + ungranted.ran.out,
    /tool tracker\/search-issues .*does not grant it/,
  )
})

void test('AC-5: a loop over a tool the project wrote stops the build, as only a connector tool gives pages', async () => {
  const message = await refuses(
    compile('flows/loops/loops.ts', 'projectTool'),
    'loop-list-not-list',
  )
  assert.match(message, /FindOrder is not a connector tool, and a loop reads only those/)
})

void test('AC: a tool used only as the source of a loop is not reported unused, with its grant', async () => {
  const { ran } = await built({
    ...both,
    steps: `${createStep}.as('first').each('found', tool('tracker/search-issues'), () => [step(tool('tracker/create-issue'))])`,
  })
  assert.equal(ran.code, 0, ran.err)
  assert.match(ran.out, /ticket: no module, \d+ steps?, 0 warnings/)
})
