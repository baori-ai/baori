import assert from 'node:assert/strict'
import { test } from 'node:test'

import { eraseEntry } from '../src/cli/erase/erase-entry.js'
import { eraseSubjectCommand, subjectEraseFlagsOf } from '../src/cli/erase/erase-subject.js'
import { receiptLines } from '../src/erase/index.js'
import { signErase } from '../src/erase/request.js'
import { sendErase } from '../src/erase/send.js'
import { commandSeams } from './release/release-projects.js'
import { fixedClock } from './release/release-support.js'
import { policyDigest, serverOf } from './road/road-support.js'
import {
  caseId,
  connectedProject,
  seededParts,
  signerOf,
  stubServer,
  type StubOptions,
} from './erase/erase-support.js'

const person = 'ana@example.com'

const run = async (args: readonly string[], presence = true, options: StubOptions = {}) => {
  const project = await connectedProject()
  const server = stubServer(options)
  const done = eraseSubjectCommand(
    subjectEraseFlagsOf(args),
    project.io,
    project.seams(server, presence),
  )
  return { project, server, done }
}

// @obligation AC-61
void test('AC-61: erase subject for production with a test key is refused before anything is sent', async () => {
  const { project, server, done } = await run(['subject', 'email', person, '--yes'], false)
  try {
    await assert.rejects(done, { code: 'signer-strict-test-key' })
    assert.deepEqual(project.scopes, ['strict'])
    assert.equal(server.log.length, 0)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-62
void test('AC-62 (PI-13), AC-15 (B-51-H): erase subject erases every seeded part and prints a receipt listing each part with counts', async () => {
  const { project, server, done } = await run(['subject', 'email', person, '--env', 'qa', '--yes'])
  try {
    assert.equal(await done, 0)
    assert.deepEqual(project.scopes, ['test'])
    for (const part of seededParts) assert.equal(server.records.get(part), 0, part)
    const [got] = server.received
    assert.deepEqual(got?.payload.subject, { kind: 'email', id: person })
    assert.equal(got.payload.scope, 'subject')
    const out = project.io.lines.join('\n')
    assert.match(
      out,
      /memory records, runs and their files, knowledge documents, entry versions, learning cases, the Brain picture, run logs, shadow answers, held test messages, people documents and every other store/u,
    )
    assert.doesNotMatch(out, /not reached here/u)
    for (const part of seededParts)
      assert.match(out, new RegExp(`${part}: 2 records erased\\.`, 'u'))
    assert.match(
      out,
      /Still inside: 2 signed releases \(removed as they age out, the last by 2027-01-02\)\./u,
    )
    assert.match(out, /Still inside: 1 backup \(they expire by 2027-01-12\)\./u)
    assert.equal(out.includes('ana'), false)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-62
void test('AC-62: a subject the erase-request contract refuses is never signed or sent', async () => {
  const { project, server, done } = await run([
    'subject',
    'email',
    'ana smith',
    '--env',
    'qa',
    '--yes',
  ])
  try {
    await assert.rejects(done, (error: Error & { code?: string }) => {
      assert.equal(error.code, 'road-refused')
      assert.match(error.message, /the id has no spaces/u)
      return true
    })
    assert.equal(server.log.length, 0)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-62
void test('AC-62: a part that could not erase every record shows its next step and the command fails', async () => {
  const args = ['subject', 'customer', 'c-42', '--env', 'qa', '--yes']
  const { project, done } = await run(args, true, { failing: true })
  try {
    assert.equal(await done, 1)
    const out = project.io.lines.join('\n')
    assert.match(
      out,
      /run_logs: 2 records erased, 2 records could not be erased\. Restart the guard/u,
    )
    assert.match(out, /Nothing else on the server still holds it\./u)
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-64
void test('AC-64: the same signed request sent twice gets the same receipt and erases nothing new', async () => {
  const project = await connectedProject()
  const server = stubServer({ seeded: 3 })
  try {
    const signing = {
      root: project.scratch.root,
      environment: 'qa',
      policyDigest,
      signer: signerOf(project.scratch.key.signer, project.scopes),
      clock: fixedClock,
      say: () => undefined,
    }
    const signed = await signErase(signing, { scope: 'subject', kind: 'email', id: person })
    const first = await sendErase(
      { server: serverOf(), environment: 'qa', fetch: server.fetch },
      signed,
    )
    const second = await sendErase(
      { server: serverOf(), environment: 'qa', fetch: server.fetch },
      signed,
    )
    assert.equal(first.again, false)
    assert.equal(second.again, true)
    assert.deepEqual(second.report, first.report)
    assert.equal(first.report.request_ref, signed.requestRef)
    for (const part of seededParts) assert.equal(server.records.get(part), 0)
    assert.match(
      receiptLines(second.report, true).join('\n'),
      /same receipt; nothing new was erased/u,
    )
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-64
void test('AC-64: a send with no answer is sent once more with the same bundle, and two failures say so plainly', async () => {
  let calls = 0
  const flaky = await run(['subject', 'email', person, '--env', 'qa', '--yes'], true, {
    before: () => {
      calls += 1
      return calls === 1 ? new TypeError('fetch failed') : undefined
    },
  })
  try {
    assert.equal(await flaky.done, 0)
    assert.equal(flaky.server.log.length, 2)
    assert.deepEqual(flaky.server.log[0]?.body, flaky.server.log[1]?.body)
  } finally {
    flaky.project.scratch.drop()
  }
  const down = await run(['subject', 'email', person, '--env', 'qa', '--yes'], true, {
    before: () => new TypeError('fetch failed'),
  })
  try {
    await assert.rejects(down.done, /Nothing answered at .*, so nothing was erased there/u)
    assert.equal(down.server.log.length, 2)
  } finally {
    down.project.scratch.drop()
  }
})

void test('erase subject refuses a redirect, another policy and an answer with no receipt for its request', async () => {
  const answers: NonNullable<StubOptions['before']>[] = [
    () => ({ status: 302, body: {} }),
    () => ({
      status: 201,
      body: {},
      headers: { 'baori-policy-digest': `sha256:${'b2'.repeat(32)}` },
    }),
    () => ({ status: 201, body: { receipt: { request_ref: 'er:other' } } }),
  ]
  for (const [index, before] of answers.entries()) {
    const ran = await run(['subject', 'email', person, '--env', 'qa', '--yes'], true, { before })
    try {
      await assert.rejects(ran.done, { name: 'RoadError' })
      assert.equal(ran.server.log.length, 1, String(index))
    } finally {
      ran.project.scratch.drop()
    }
  }
})

void test('erase subject asks once, needs a server, and refuses bad flags', async () => {
  const project = await connectedProject(false)
  const server = stubServer()
  try {
    const flags = subjectEraseFlagsOf(['subject', 'email', person])
    assert.equal(await eraseSubjectCommand(flags, project.io, project.seams(server)), 1)
    assert.match(project.io.errors.join('\n'), /Run it again with --yes/u)
    const no = { ...project.seams(server), confirm: () => Promise.resolve(false) }
    assert.equal(await eraseSubjectCommand(flags, project.io, no), 1)
    const yes = { ...project.seams(server), confirm: () => Promise.resolve(true) }
    await assert.rejects(eraseSubjectCommand(flags, project.io, yes), { code: 'road-no-server' })
    assert.equal(
      await eraseSubjectCommand(flags, project.io, { confirm: () => Promise.resolve(true) }),
      1,
    )
    assert.equal(server.log.length, 0)
  } finally {
    project.scratch.drop()
  }
  for (const args of [
    ['case', 'email', person],
    ['subject', 'email'],
    ['subject', 'email', person, 'more'],
    ['subject', 'Email!', person],
    ['subject', 'email', 'a\nb'],
    ['subject', 'email', person, '--no'],
    ['subject', 'email', person, '--env', 'Prod'],
  ])
    assert.throws(() => subjectEraseFlagsOf(args), { code: 'bad-flag' }, args.join(' '))
})

// @obligation AC-62
void test('AC-62: baori erase routes subject and case through the CLI seams: the release signer and the fetch', async () => {
  const project = await connectedProject()
  const server = stubServer()
  try {
    const base = commandSeams(project.scratch)
    const seams = {
      buildGuard: base.buildGuard,
      fetch: server.fetch,
      release: {
        ...base.release,
        clock: fixedClock,
        signer: signerOf(project.scratch.key.signer, project.scopes),
      },
    }
    const subject = ['--env', 'qa', 'subject', 'email', person, '--yes']
    assert.equal(await eraseEntry(subject, project.io, seams), 0)
    assert.equal(await eraseEntry(['case', caseId, '--env', 'qa', '--yes'], project.io, seams), 0)
    assert.deepEqual(
      server.received.map(({ payload }) => payload.scope ?? 'case'),
      ['subject', 'case'],
    )
  } finally {
    project.scratch.drop()
  }
})

// @obligation AC-62
void test('AC-62: the receipt says when no store held anything and gives a run-again step for a failed part', () => {
  const report = {
    request_ref: 'er:abcdefgh',
    subject_fingerprint: `sha256:${'5a'.repeat(32)}`,
    parts: [],
    still_held: [{ where: 'signed_release' as const, until: '2026-12-01T00:00:00Z' }],
  }
  assert.deepEqual(receiptLines(report, false).slice(1), [
    'No store on the server held anything about it.',
    'Still inside: 1 signed release (removed as they age out, the last by 2026-12-01).',
  ])
  const failed = { ...report, parts: [{ part: 'run_logs', erased: 0, failed: 1 }], still_held: [] }
  assert.equal(
    receiptLines(failed, false)[1],
    'run_logs: 0 records erased, 1 record could not be erased. Run baori erase again.',
  )
})

// @obligation AC-64
void test('AC-64: an answer with no case list erases no case, and an answer that is not an object is refused', async () => {
  const project = await connectedProject()
  const server = stubServer({ seeded: 1 })
  try {
    const signed = await signErase(
      {
        root: project.scratch.root,
        environment: 'qa',
        policyDigest,
        signer: signerOf(project.scratch.key.signer, project.scopes),
        clock: fixedClock,
        say: () => undefined,
      },
      { scope: 'subject', kind: 'email', id: person },
    )
    const listless: typeof fetch = async (url, init) => {
      const real = await server.fetch(url, init)
      const body = (await real.json()) as Record<string, unknown>
      return new Response(JSON.stringify({ ...body, erased_cases: 'none' }), {
        status: real.status,
      })
    }
    const sent = await sendErase({ server: serverOf(), environment: 'qa', fetch: listless }, signed)
    assert.deepEqual(sent.erasedCases, [])
    const bare: typeof fetch = () => Promise.resolve(new Response('null', { status: 201 }))
    await assert.rejects(
      sendErase({ server: serverOf(), environment: 'qa', fetch: bare }, signed),
      { code: 'road-refused' },
    )
  } finally {
    project.scratch.drop()
  }
})
