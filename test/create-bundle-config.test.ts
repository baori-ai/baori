import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand } from '../packages/baori/src/cli/create/create-command.js'
import { bundleFile } from '../packages/baori/src/create/bundle-file.js'
import { createProject } from '../packages/baori/src/create/create.js'
import { BUNDLED_PAQAD_VERSION } from '../packages/baori/src/create/paqad-version.js'
import { sandboxSettingsWriter } from '../packages/baori/src/sandbox/writer.js'

const draft = {
  schema_version: '1.0.0',
  doc_type: 'baori.draft',
  name: 'refund-helper',
  job: 'Answers refund requests and proposes a refund for a person to approve.',
  never: ['Never refund more than the order total.'],
  limit: { amount_minor: 5000, currency: 'EUR' },
  shaping: 'ask-each-time',
  case_id: 'C-01M89HTRXP29V1Q0SWGP814FR5',
  steps: [
    { id: 'read_request', title: 'Read the request', kind: 'ai' },
    { id: 'approve', title: 'A person approves', kind: 'approval' },
  ],
  connections: [{ name: 'shop', driver: '@baori/connector-shopify' }],
} as never

const seams = (): Parameters<typeof createProject>[2] => ({
  sandbox: sandboxSettingsWriter(),
  git: { commit: () => Promise.resolve() },
  clock: () => new Date(),
  tempDir: () => Promise.resolve(mkdtempSync(join(tmpdir(), 'baori-bundle-'))),
})

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? walk(join(dir, entry.name)) : [join(dir, entry.name)],
  )
}

const BUNDLE = '.paqad/configs/bundle.yaml'

// @obligation AC-13
void test('AC-13: bundle.yaml is block style with Baori identity and the pinned version', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    const created = await createProject(target, draft, seams())
    assert.ok(created.written.includes(BUNDLE))
    const text = readFileSync(join(target, BUNDLE), 'utf8')
    assert.equal(
      text,
      [
        'schema_version: 1',
        'display_name: Baori',
        'plugin_id: baori@eliyce',
        'marketplace:',
        '  key: eliyce',
        '  source:',
        '    source: github',
        '    repo: Eliyce/plugins',
        'agent_prefix: baori-',
        `managed_version: ${BUNDLED_PAQAD_VERSION}`,
        '',
      ].join('\n'),
    )
    assert.ok(bundleFile('9.9.9').text.includes('managed_version: 9.9.9'))
    for (const file of walk(target).filter((path) => path.endsWith('.gitignore')))
      assert.doesNotMatch(readFileSync(file, 'utf8'), /paqad|bundle\.yaml/u)
    assert.ok(created.written.includes(BUNDLE))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

const pinVersion = (
  JSON.parse(readFileSync('plugins/baori/paqad-pin.json', 'utf8')) as { version: string }
).version

// @obligation AC-13
void test('AC-13: the bundled version equals the version in paqad-pin.json', () => {
  assert.equal(pinVersion, BUNDLED_PAQAD_VERSION)
  assert.equal(pinVersion, '1.136.1')
  assert.ok(bundleFile().text.includes(`managed_version: ${pinVersion}`))
})

// @obligation AC-14
void test('AC-14: no written file holds $PAQAD_FRAMEWORK_HOME', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    await createProject(target, draft, seams())
    for (const file of walk(target))
      assert.ok(!readFileSync(file, 'utf8').includes('$PAQAD_FRAMEWORK_HOME'), file)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-27
void test('AC-27: an existing .paqad/ gets only a missing bundle.yaml and nothing else changes', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    mkdirSync(join(target, '.paqad', 'configs'), { recursive: true })
    const mine = join(target, '.paqad', 'configs', 'paqad.yaml')
    writeFileSync(mine, 'schema_version: 1\n# mine\n')
    const profile = join(target, '.paqad', 'project-profile.yaml')
    writeFileSync(profile, 'project:\n  name: old\n')
    const created = await createProject(target, draft, seams())
    assert.equal(readFileSync(mine, 'utf8'), 'schema_version: 1\n# mine\n')
    assert.equal(readFileSync(profile, 'utf8'), 'project:\n  name: old\n')
    assert.ok(created.written.includes(BUNDLE))
    assert.ok(!created.written.includes('.paqad/configs/models.yaml'))
    assert.equal(readFileSync(join(target, BUNDLE), 'utf8'), bundleFile().text)
    const other = join(root, 'q')
    mkdirSync(join(other, '.paqad', 'configs'), { recursive: true })
    writeFileSync(join(other, BUNDLE), 'plugin_id: baori@eliyce\nmanaged_version: 1.0.0\n')
    await createProject(other, draft, seams())
    assert.equal(
      readFileSync(join(other, BUNDLE), 'utf8'),
      'plugin_id: baori@eliyce\nmanaged_version: 1.0.0\n',
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

/** Orders two (path, contents) pairs by path. */
const byPath = (x: [string, string], y: [string, string]): number => x[0].localeCompare(y[0])

/** Every file under dir with its contents, relative to dir, sorted. */
const snapshot = (dir: string): [string, string][] =>
  walk(dir)
    .map((file): [string, string] => [file.slice(dir.length + 1), readFileSync(file, 'utf8')])
    .sort(byPath)

// @obligation AC-27
void test('AC-27: running baori create again in a project it made adds only a missing bundle.yaml', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    await createProject(target, draft, seams())
    rmSync(join(target, BUNDLE))
    const before = snapshot(target)
    const lines: string[] = []
    const io = { cwd: root, out: (line: string) => lines.push(line), err: () => undefined }
    const draftFile = join(root, 'draft.json')
    writeFileSync(draftFile, JSON.stringify(draft))
    const code = await createCommand({ folder: 'p', draft: draftFile }, io, seams())
    assert.equal(code, 0)
    assert.deepEqual(
      snapshot(target),
      [...before, [BUNDLE, bundleFile().text] as [string, string]].sort(byPath),
    )
    assert.equal(lines.length, 1)
    assert.match(
      lines[0] ?? '',
      /^Added \.paqad\/configs\/bundle\.yaml .*no other file changed\.$/u,
    )
    await assert.rejects(createProject(target, draft, seams()), /already holds a Baori project/u)
    assert.deepEqual(
      snapshot(target),
      [...before, [BUNDLE, bundleFile().text] as [string, string]].sort(byPath),
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

const quiet = (root: string, lines: string[]) => ({
  cwd: root,
  out: (line: string) => lines.push(line),
  err: () => undefined,
})

// @obligation AC-60
// @obligation EA-60
void test('AC-60: baori create with no --draft adds only the bundle file to an older project', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    await createProject(target, draft, seams())
    rmSync(join(target, BUNDLE))
    const before = snapshot(target)
    const lines: string[] = []
    const code = await createCommand({ folder: 'p', draft: undefined }, quiet(root, lines), seams())
    assert.equal(code, 0)
    assert.deepEqual(
      snapshot(target),
      [...before, [BUNDLE, bundleFile().text] as [string, string]].sort(byPath),
    )
    assert.match(lines[0] ?? '', /^Added \.paqad\/configs\/bundle\.yaml /u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-61
// @obligation EA-61
void test('AC-61: baori create with no --draft twice on a project with the bundle changes nothing', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    const target = join(root, 'p')
    await createProject(target, draft, seams())
    const before = snapshot(target)
    const lines: string[] = []
    for (let run = 0; run < 2; run++)
      assert.equal(
        await createCommand({ folder: 'p', draft: undefined }, quiet(root, lines), seams()),
        0,
      )
    assert.equal(lines.length, 2)
    for (const line of lines)
      assert.ok(line.includes('already has .paqad/configs/bundle.yaml; nothing changed'))
    assert.deepEqual(snapshot(target), before)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-62
// @obligation EA-62
void test('AC-62: baori create with no --draft in a folder that is not a Baori project is refused', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-bundle-c-'))
  try {
    await assert.rejects(
      createCommand({ folder: undefined, draft: undefined }, quiet(root, []), seams()),
      /no draft description/iu,
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
