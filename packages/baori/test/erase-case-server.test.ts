import assert from 'node:assert/strict'
import { existsSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkEraseRequest } from '@baori/contract'

import { eraseCommand, eraseFlagsOf } from '../src/cli/erase/erase-command.js'
import { eraseEntry } from '../src/cli/erase/erase-entry.js'
import { caseIdDigest, erasedPath, readErased } from '../src/erase/index.js'
import { casePathsOf } from '../src/seams/case.js'
import { commandSeams, pinned } from './release/release-projects.js'
import { policyDigest } from './road/road-support.js'
import { caseId, connectedProject, origin, stubServer } from './erase/erase-support.js'

// @obligation AC-60
void test('AC-60: erase case sends one signed erase request to the connected server and removes the local case', async () => {
  const project = await connectedProject()
  const server = stubServer()
  try {
    const flags = eraseFlagsOf(['case', caseId, '--env', 'staging', '--yes'])
    const code = await eraseCommand(flags, project.io, project.seams(server))
    assert.equal(code, 0)
    assert.equal(server.log.length, 1)
    const [sent] = server.log
    assert.equal(sent?.method, 'POST')
    assert.equal(sent.url, `${origin}/_baori/v1/environments/staging/erase`)
    assert.equal(sent.redirect, 'error')
    const [got] = server.received
    assert.equal(got?.payloadType, 'application/vnd.baori.erase-request.v1+json')
    assert.equal(checkEraseRequest(got.payload).ok, true)
    assert.equal(got.payload.case_fingerprint, project.fingerprint)
    assert.equal(got.payload.application, pinned.id)
    assert.equal(got.payload.policy_digest, policyDigest)
    assert.deepEqual(project.scopes, ['test'])
    assert.equal(existsSync(join(project.scratch.root, casePathsOf(caseId).real)), false)
    assert.ok(project.io.lines.some((line) => line.startsWith('Erase receipt er:')))
    const erased = await readErased(project.scratch.root)
    assert.deepEqual(erased.case_id_digests, [caseIdDigest(caseId)])
    assert.deepEqual(erased.case_fingerprints, [project.fingerprint])
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: erase case for production signs at strict scope and a server refusal leaves the local case whole', async () => {
  const project = await connectedProject()
  const server = stubServer({
    before: () => ({
      status: 403,
      body: { code: 'erase-not-authorised', sentence: 'That key may not erase here' },
    }),
  })
  try {
    const flags = eraseFlagsOf(['case', caseId, '--yes'])
    await assert.rejects(eraseCommand(flags, project.io, project.seams(server)), {
      name: 'RoadError',
      serverCode: 'erase-not-authorised',
      message: 'That key may not erase here.',
    })
    assert.deepEqual(project.scopes, ['strict'])
    assert.equal(existsSync(join(project.scratch.root, casePathsOf(caseId).real)), true)
    assert.equal(existsSync(join(project.scratch.root, erasedPath)), false)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: erase case with no connected server erases this laptop, says so and records the erased case', async () => {
  const project = await connectedProject(false)
  const server = stubServer()
  try {
    const code = await eraseCommand(
      eraseFlagsOf(['case', caseId, '--yes']),
      project.io,
      project.seams(server),
    )
    assert.equal(code, 0)
    assert.equal(server.log.length, 0)
    assert.ok(project.io.lines.includes('No server is connected, so only this laptop is erased.'))
    const record = readFileSync(join(project.scratch.root, erasedPath), 'utf8')
    assert.match(record, new RegExp(caseIdDigest(caseId), 'u'))
    assert.equal(record.includes(caseId), false)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: erase case refuses a bad --env and asks about the server too when one is wired', async () => {
  assert.throws(() => eraseFlagsOf(['case', caseId, '--env', 'Prod!']), { code: 'bad-flag' })
  const project = await connectedProject()
  const server = stubServer()
  const asked: string[] = []
  try {
    const seams = {
      ...project.seams(server),
      confirm: (question: string) => {
        asked.push(question)
        return Promise.resolve(false)
      },
    }
    assert.equal(await eraseCommand(eraseFlagsOf(['case', caseId]), project.io, seams), 1)
    assert.match(asked[0] ?? '', /here and on the connected server/u)
    assert.equal(server.log.length, 0)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: the server is asked by the frozen fingerprint, and a case with no fingerprint is refused before any erase', async () => {
  const frozenPrint = `sha256:${'f0'.repeat(32)}`
  const project = await connectedProject()
  const server = stubServer()
  try {
    const entry = { fingerprint: frozenPrint, case_test: frozenPrint, made_up: frozenPrint }
    writeFileSync(
      join(project.scratch.root, '.baori/frozen.json'),
      JSON.stringify({ cases: { [caseId]: entry } }),
    )
    const flags = eraseFlagsOf(['case', caseId, '--env', 'qa', '--yes'])
    assert.equal(await eraseCommand(flags, project.io, project.seams(server)), 0)
    assert.equal(server.received[0]?.payload.case_fingerprint, frozenPrint)
  } finally {
    project.scratch.drop()
  }
  const bare = await connectedProject()
  try {
    rmSync(join(bare.scratch.root, casePathsOf(caseId).real))
    const flags = eraseFlagsOf(['case', caseId, '--env', 'qa', '--yes'])
    await assert.rejects(eraseCommand(flags, bare.io, bare.seams(server)), /has no fingerprint/u)
    assert.equal(existsSync(join(bare.scratch.root, casePathsOf(caseId).madeUp)), true)
  } finally {
    bare.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: baori erase case through the CLI with no server connected erases this laptop only', async () => {
  const project = await connectedProject(false)
  try {
    const base = commandSeams(project.scratch)
    const seams = { buildGuard: base.buildGuard, release: base.release, terminal: () => undefined }
    assert.equal(await eraseEntry(['case', caseId, '--yes'], project.io, seams), 0)
    assert.ok(project.io.lines.includes('No server is connected, so only this laptop is erased.'))
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: a case with no fingerprint and no connected server is erased here and recorded by its id digest', async () => {
  const project = await connectedProject(false)
  try {
    rmSync(join(project.scratch.root, casePathsOf(caseId).real))
    const code = await eraseCommand(
      eraseFlagsOf(['case', caseId, '--yes']),
      project.io,
      project.seams(stubServer()),
    )
    assert.equal(code, 0)
    const record = readFileSync(join(project.scratch.root, erasedPath), 'utf8')
    assert.match(record, new RegExp(caseIdDigest(caseId), 'u'))
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-1602
void test('AC-1602: with a road wired but no server record the question does not name the connected server', async () => {
  const project = await connectedProject(false)
  const server = stubServer()
  const asked: string[] = []
  try {
    const seams = {
      ...project.seams(server),
      confirm: (question: string) => {
        asked.push(question)
        return Promise.resolve(false)
      },
    }
    assert.equal(await eraseCommand(eraseFlagsOf(['case', caseId]), project.io, seams), 1)
    assert.equal(asked[0]?.includes('connected server'), false)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-1602
void test('AC-1602: with a server record the question says here and on the connected server', async () => {
  const project = await connectedProject()
  const server = stubServer()
  const asked: string[] = []
  try {
    const seams = {
      ...project.seams(server),
      confirm: (question: string) => {
        asked.push(question)
        return Promise.resolve(false)
      },
    }
    assert.equal(await eraseCommand(eraseFlagsOf(['case', caseId]), project.io, seams), 1)
    assert.match(asked[0] ?? '', /here and on the connected server/u)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-1603
void test('AC-1603: erase-entry confirms through the terminal seam as sync does, and asks again on a no', async () => {
  const project = await connectedProject(false)
  const asked: string[] = []
  try {
    const base = commandSeams(project.scratch)
    const seams = {
      buildGuard: base.buildGuard,
      release: base.release,
      terminal: () => (question: string) => {
        asked.push(question)
        return Promise.resolve(false)
      },
    }
    assert.equal(await eraseEntry(['case', caseId], project.io, seams), 1)
    assert.equal(asked.length, 1)
  } finally {
    project.scratch.drop()
  }
})
