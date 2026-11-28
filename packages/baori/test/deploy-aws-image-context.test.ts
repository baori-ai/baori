import assert from 'node:assert/strict'
import { existsSync, readdirSync, symlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildAgentImage } from '../src/cli/build/image/build-image.js'
import type { BuildImage } from '../src/cli/build/image/docker.js'
import { kit } from './ship/deploy-aws-image-support.js'

// @obligation AC-10
// @obligation LW-03

const imageOptions = (root: string, seen: string[], build?: BuildImage) => ({
  root,
  tag: 'agent:1',
  runtimeImage: 'rt@sha256:x',
  port: 4317,
  maxMb: 500,
  build:
    build ??
    ((request) => {
      seen.push(readdirSync(request.contextDir, { recursive: true }).join(','))
      return Promise.resolve({ tag: request.tag, digest: 'sha256:1', bytes: 10 })
    }),
})

void test('AC-10: a store.json or connections.json field outside names and endpoints refuses the image build, naming the file and not the value', async () => {
  const k = kit()
  try {
    const seenContexts: string[] = []
    writeFileSync(
      join(k.p.root, '.baori/store.json'),
      JSON.stringify({ store: 1, connection: 'main', password: 'PLANTED-DB-PASSWORD' }),
    )
    await assert.rejects(buildAgentImage(imageOptions(k.p.root, seenContexts)), (error: Error) => {
      assert.match(
        error.message,
        /\.baori\/store\.json holds fields outside the names and endpoints/u,
      )
      assert.ok(!error.message.includes('PLANTED-DB-PASSWORD'))
      return true
    })
    writeFileSync(
      join(k.p.root, '.baori/store.json'),
      JSON.stringify({ store: 1, connection: 'main' }),
    )
    writeFileSync(
      join(k.p.root, '.baori/connections.json'),
      JSON.stringify({
        format: 1,
        connections: {
          main: { driver: 'postgres', settings: {}, env: [], url: 'postgres://u:PLANTED@h/db' },
        },
      }),
    )
    await assert.rejects(
      buildAgentImage(imageOptions(k.p.root, seenContexts)),
      /\.baori\/connections\.json holds fields outside/u,
    )
    assert.deepEqual(seenContexts, [])
  } finally {
    k.p.drop()
  }
})

void test('AC-10: a .env file in the project never enters the build context', async () => {
  const k = kit()
  try {
    writeFileSync(join(k.p.root, '.env'), 'SECRET=planted')
    writeFileSync(join(k.p.root, '.env.local'), 'SECRET=planted')
    writeFileSync(join(k.p.root, '.baori/plans/.env'), 'SECRET=planted')
    writeFileSync(join(k.p.root, '.baori/plans/a.json'), '{}')
    const seenContexts: string[] = []
    await buildAgentImage(imageOptions(k.p.root, seenContexts))
    const [context] = seenContexts
    assert.ok(context !== undefined)
    assert.ok(!context.includes('.env'))
    assert.match(context, /plans[/\\]a\.json/u)
    assert.match(context, /entries\.json/u)
    assert.ok(existsSync(join(k.p.root, '.env')))
  } finally {
    k.p.drop()
  }
})

void test('AC-10: a symbolic link under .baori, to a .env file or anywhere, refuses the image build and copies nothing', async () => {
  const k = kit()
  try {
    writeFileSync(join(k.p.root, '.env'), 'SECRET=PLANTED-LINKED-SECRET')
    symlinkSync(join(k.p.root, '.env'), join(k.p.root, '.baori/plans/x.json'))
    const seenContexts: string[] = []
    await assert.rejects(buildAgentImage(imageOptions(k.p.root, seenContexts)), (error: Error) => {
      assert.match(error.message, /\.baori[/\\]plans[/\\]x\.json is a symbolic link/u)
      assert.ok(!error.message.includes('PLANTED-LINKED-SECRET'))
      return true
    })
    assert.deepEqual(seenContexts, [])
  } finally {
    k.p.drop()
  }
})
