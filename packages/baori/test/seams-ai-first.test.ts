import assert from 'node:assert/strict'
import { test } from 'node:test'

import type {
  CreateSeams,
  EnvironmentsDoc,
  EnvironmentsFile,
  EraseSubjectReport,
  KeepAwakeRecord,
  PasteKeySink,
  ReceiptSources,
  SandboxSettingsWriter,
  SeamError,
  SetAsideReader,
  StateReader,
  StateWriter,
} from '../src/seams/ai-first.js'

/** True only when the two types are the same; a compile error otherwise, through the constants below. */
type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false

const membersFrozen: [
  Same<keyof SeamError, 'code' | 'next_step'>,
  Same<keyof SandboxSettingsWriter, 'write' | 'check'>,
  Same<keyof CreateSeams, 'sandbox' | 'git' | 'clock' | 'tempDir'>,
  Same<keyof SetAsideReader, 'isSetAside'>,
  Same<keyof StateWriter, 'write' | 'heartbeat'>,
  Same<keyof StateReader, 'read'>,
  Same<keyof ReceiptSources, 'paqadRecords' | 'caseFiles' | 'grant'>,
  Same<keyof EnvironmentsFile, 'load' | 'resolve'>,
  Same<
    keyof KeepAwakeRecord,
    'schema_version' | 'held' | 'started_at' | 'limit_ms' | 'released_reason'
  >,
  Same<keyof EraseSubjectReport, 'request_ref' | 'subject_fingerprint' | 'parts' | 'still_held'>,
  Same<keyof PasteKeySink, 'put'>,
  Same<
    KeepAwakeRecord['released_reason'],
    'finished' | 'failed' | 'crashed' | 'time_limit' | undefined
  >,
  Same<EraseSubjectReport['still_held'][number]['where'], 'signed_release' | 'backup'>,
  Same<Parameters<SandboxSettingsWriter['write']>[1], readonly ('claude-code' | 'codex')[]>,
] = [true, true, true, true, true, true, true, true, true, true, true, true, true, true]

const doc: EnvironmentsDoc = {
  schema_version: '1.0.0',
  doc_type: 'baori.environments',
  environments: { staging: { rules: 'test' } },
}

const sandbox: SandboxSettingsWriter = {
  write: (_root, hosts) => Promise.resolve({ written: hosts.map((host) => `${host}.json`) }),
  check: (root) =>
    Promise.resolve(
      root === ''
        ? {
            ok: false,
            code: 'sandbox_unavailable',
            next_step: 'Install the sandbox, then try again.',
          }
        : { ok: true },
    ),
}

const create: CreateSeams = {
  sandbox,
  git: { commit: () => Promise.resolve() },
  clock: () => new Date('2026-11-27T10:00:00Z'),
  tempDir: () => Promise.resolve('/tmp/x'),
}

const environments: EnvironmentsFile = {
  load: () => Promise.resolve(doc),
  resolve: (file, branch) =>
    branch === 'main'
      ? {
          name: 'staging',
          from: 'branch',
          environment: file.environments.staging ?? { rules: 'test' },
        }
      : { code: 'environment_unknown', next_step: 'Add a route for this branch.' },
}

const record: KeepAwakeRecord = {
  schema_version: 1,
  held: false,
  started_at: '2026-11-27T10:00:00Z',
  limit_ms: 10_800_000,
  released_reason: 'finished',
}

const report: EraseSubjectReport = {
  request_ref: 'sha256:00',
  subject_fingerprint: 'sha256:01',
  parts: [{ part: 'cases', erased: 1, failed: 0 }],
  still_held: [{ where: 'backup', until: '2026-12-27T00:00:00Z' }],
}

// @obligation AC-9
void test('AC-9: the ten Phase I seams are exported with the members frozen in the spec', async () => {
  assert.equal(membersFrozen.length, 14)
  assert.ok(membersFrozen.every(Boolean))
  assert.deepEqual(await create.sandbox.write('/p', ['claude-code', 'codex']), {
    written: ['claude-code.json', 'codex.json'],
  })
  assert.deepEqual(await sandbox.check(''), {
    ok: false,
    code: 'sandbox_unavailable',
    next_step: 'Install the sandbox, then try again.',
  })
  assert.deepEqual(await sandbox.check('/p'), { ok: true })
  assert.equal(create.clock().toISOString(), '2026-11-27T10:00:00.000Z')
  assert.equal(await create.tempDir(), '/tmp/x')
  await create.git.commit('/p', ['.baori/set-aside'], 'Set Baori aside')
  const loaded = await environments.load('/p')
  assert.deepEqual(environments.resolve(loaded, 'main'), {
    name: 'staging',
    from: 'branch',
    environment: { rules: 'test' },
  })
  assert.equal((environments.resolve(loaded, 'x') as SeamError).code, 'environment_unknown')
  assert.equal(record.schema_version, 1)
  assert.equal(report.parts[0]?.erased, 1)
})
