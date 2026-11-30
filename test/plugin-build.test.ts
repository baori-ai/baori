import assert from 'node:assert/strict'
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { createHash } from 'node:crypto'

interface BuildOptions {
  paqadDir: string
  outDir: string
  pinFile?: string
  packagesDir?: string
  standIn?: boolean
}
interface BuildApi {
  buildPlugin(options: BuildOptions): Promise<{ version: string }>
  treeFingerprint(dir: string): string
  builtFiles(dir: string): string[]
  skillProblems(options: { pluginDir: string; toolNames: string[] }): Promise<string[]>
}
interface SweepHook {
  sweepLine(
    root: string,
    load: () => Promise<{ sweepErased(root: string): Promise<string[]> }>,
  ): Promise<string>
}

const script = '../scripts/plugin-build.mjs'
const hookFile = '../plugins/baori/hooks/erase-sweep.mjs'
const build = (await import(script)) as BuildApi
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-stand-in')
const scratch = mkdtempSync(join(tmpdir(), 'plugin-build-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const fingerprint = readFileSync(join(standIn, 'fingerprint.txt'), 'utf8').trim()
const pinFile = (version: string, print: string): string => {
  const file = join(scratch, `pin-${Math.random().toString(36).slice(2)}.json`)
  writeFileSync(file, JSON.stringify({ version, fingerprint: print }))
  return file
}
const goodPin = (): string => pinFile('0.0.0-stand-in', fingerprint)

/** A small packages folder: the build copies bin, dist and package.json of baori and mcp. */
function fakePackages(): string {
  const dir = mkdtempSync(join(scratch, 'packages-'))
  for (const name of ['baori', 'mcp']) {
    mkdirSync(join(dir, name, 'bin'), { recursive: true })
    mkdirSync(join(dir, name, 'dist'), { recursive: true })
    writeFileSync(join(dir, name, 'bin', 'x.js'), '')
    writeFileSync(join(dir, name, 'dist', 'index.js'), '')
    writeFileSync(join(dir, name, 'package.json'), JSON.stringify({ name, version: '1.2.3' }))
  }
  return dir
}

const out = (): string => mkdtempSync(join(scratch, 'out-'))
interface Doc {
  version: string
  bundled: { paqad: { version: string; fingerprint: string }; stand_in: boolean }
  mcpServers: Record<string, unknown>
  hooks: Record<string, { hooks: { command: string }[] }[]>
  tools: { name: string }[]
}
const readOut = (dir: string, file: string): Doc =>
  JSON.parse(readFileSync(join(dir, file), 'utf8')) as Doc

async function built(pinPath = goodPin()): Promise<string> {
  const dir = out()
  await build.buildPlugin({
    paqadDir: standIn,
    outDir: dir,
    pinFile: pinPath,
    packagesDir: fakePackages(),
    standIn: true,
  })
  return dir
}

// @obligation AC-92
void test('AC-92 (PI-23): the built manifest records the Paqad version and fingerprint, for both hosts', async () => {
  const dir = await built()
  const manifests: [string, string][] = [
    ['claude-code', '.claude-plugin/plugin.json'],
    ['codex', '.codex-plugin/plugin.json'],
  ]
  for (const [host, file] of manifests) {
    const manifest = readOut(join(dir, host), file)
    assert.equal(manifest.bundled.paqad.version, '0.0.0-stand-in')
    assert.equal(manifest.bundled.paqad.fingerprint, fingerprint)
    assert.equal(manifest.version, '1.2.3')
  }
})

// @obligation AC-93
void test('AC-93 (PI-23): a stand-in whose fingerprint or version does not match the pin is refused', async () => {
  const options = { paqadDir: standIn, outDir: out(), packagesDir: fakePackages(), standIn: true }
  await assert.rejects(
    build.buildPlugin({ ...options, pinFile: pinFile('0.0.0-stand-in', 'sha256:00') }),
    /fingerprint/u,
  )
  await assert.rejects(
    build.buildPlugin({ ...options, pinFile: pinFile('9.9.9', fingerprint) }),
    /version/u,
  )
  await assert.rejects(build.buildPlugin({ ...options, pinFile: pinFile('', '') }), /pin is empty/u)
})

// @obligation AC-3
void test('the shipped pin is 1.134.0 with a sha256 fingerprint', () => {
  const pin = JSON.parse(readFileSync(join(repo, 'plugins/baori/paqad-pin.json'), 'utf8')) as {
    version: string
    fingerprint: string
  }
  assert.equal(pin.version, '1.134.0')
  assert.match(pin.fingerprint, /^sha256:[0-9a-f]{64}$/u)
  const note = readFileSync(join(repo, 'plugins/baori/paqad-pin.md'), 'utf8')
  assert.ok(
    note.includes('sha512-HTMoRdPpCwQ1Z2dwtlWs3Lz1VkVHquC9GurvkecFnMFDb+EckUI0IJZKZCvzaUye'),
  )
})

// @obligation AC-3
void test('the real build refuses the stand-in even with a matching tree', async () => {
  await assert.rejects(
    build.buildPlugin({
      paqadDir: standIn,
      outDir: out(),
      packagesDir: fakePackages(),
      pinFile: goodPin(),
    }),
    /stand-in for tests/u,
  )
})

// @obligation AC-4
void test('a pinned Paqad with no release record is refused, not skipped', async () => {
  const bare = mkdtempSync(join(scratch, 'npm-tarball-'))
  writeFileSync(join(bare, 'package.json'), '{"name":"paqad-ai","version":"1.134.0"}')
  await assert.rejects(
    build.buildPlugin({ paqadDir: bare, outDir: out(), packagesDir: fakePackages() }),
    /release\.json is missing/u,
  )
})

// @obligation AC-93
void test('AC-93 (PI-23): a changed Paqad file changes the fingerprint and is refused', async () => {
  const copy = join(scratch, 'changed')
  cpSync(standIn, copy, { recursive: true })
  writeFileSync(join(copy, 'bin/paqad-mcp.mjs'), '// changed\n')
  await assert.rejects(
    build.buildPlugin({
      paqadDir: copy,
      outDir: out(),
      pinFile: goodPin(),
      packagesDir: fakePackages(),
      standIn: true,
    }),
    /fingerprint/u,
  )
})

// @obligation AC-93
void test('AC-93 (PI-23): the stand-in fixture fingerprint is the computed one', () => {
  assert.equal(build.treeFingerprint(standIn), fingerprint)
})

// @obligation AC-93
void test('AC-93 (PI-23): a handshake or a document that breaks the standard or the shape is refused', async () => {
  const copy = join(scratch, 'broken')
  cpSync(standIn, copy, { recursive: true })
  const handshake = readOut(copy, 'handshake.json')
  handshake.tools = [{ name: 'paqad_status' }]
  writeFileSync(join(copy, 'handshake.json'), JSON.stringify(handshake))
  writeFileSync(join(copy, 'contracts/stage-record.json'), '{"stage":"x"}')
  const print = build.treeFingerprint(copy)
  writeFileSync(join(copy, 'fingerprint.txt'), print)
  await assert.rejects(
    build.buildPlugin({
      paqadDir: copy,
      outDir: out(),
      pinFile: pinFile('0.0.0-stand-in', print),
      packagesDir: fakePackages(),
      standIn: true,
    }),
    /name-shape[^]*stage-record\.json/u,
  )
})

// @obligation AC-94
void test('AC-94 (PI-23): the built bundle lists no stand-in fixture path and the source names none', async () => {
  const dir = await built()
  for (const host of ['claude-code', 'codex']) {
    const files: string[] = build.builtFiles(join(dir, host))
    assert.ok(files.length > 0)
    assert.deepEqual(
      files.filter((file) => /paqad-stand-in|__fixtures__/u.test(file)),
      [],
    )
  }
  const text = [
    readFileSync(join(repo, 'plugins/baori/plugin.json'), 'utf8'),
    readFileSync(join(repo, 'scripts/plugin-build.mjs'), 'utf8').replace(/^\/\/.*$/gmu, ''),
  ].join('\n')
  assert.ok(!text.includes('paqad-stand-in'))
  assert.equal(
    readOut(join(dir, 'claude-code'), '.claude-plugin/plugin.json').bundled.stand_in,
    true,
  )
})

// @obligation AC-95
void test('AC-95 (PI-23): one MCP server per product with no prefix, hooks call baori hook and baori band, no agents folder', async () => {
  const dir = join(await built(), 'claude-code')
  const servers = readOut(dir, '.mcp.json').mcpServers
  assert.deepEqual(Object.keys(servers), ['baori', 'checks'])
  for (const name of Object.keys(servers)) assert.ok(!/^(baori|paqad|egret)[_-]/u.test(name))
  const hooks = readOut(dir, 'hooks/hooks.json').hooks
  const commands = Object.values(hooks).flatMap((one) =>
    one.flatMap((entry) => entry.hooks.map((hook) => hook.command)),
  )
  assert.ok(commands.some((one) => one.endsWith('baori.js hook:scrub')))
  assert.ok(commands.some((one) => one.endsWith('baori.js band')))
  assert.ok(commands.some((one) => one.endsWith('hooks/erase-sweep.mjs')))
  assert.ok(commands.some((one) => one.endsWith('runtime/paqad/bin/paqad-ai.mjs hook:pre-tool')))
  assert.deepEqual(
    build.builtFiles(dir).filter((file: string) => file.startsWith('agents/')),
    [],
  )
  assert.deepEqual(
    Object.keys(readOut(join(dir, '..', 'codex'), '.codex-plugin/plugin.json').mcpServers),
    ['baori', 'checks'],
  )
})

// @obligation AC-95
void test('AC-95 (PI-23): the erase sweep hook calls sweepErased for the project and says what it removed', async () => {
  const hook = (await import(hookFile)) as SweepHook
  let asked = ''
  const line = await hook.sweepLine('/project', () =>
    Promise.resolve({
      sweepErased: (root: string): Promise<string[]> => {
        asked = root
        return Promise.resolve(['a', 'b'])
      },
    }),
  )
  assert.equal(asked, '/project')
  assert.match(line, /removed 2 erased case/u)
  assert.equal(
    await hook.sweepLine('/p', () => Promise.resolve({ sweepErased: () => Promise.resolve([]) })),
    '',
  )
})

/** A plugin folder copy with one skill, to run the skill checks on. */
function pluginWith(skill: { name: string; text: string; record?: boolean | 'wrong' }): string {
  const dir = mkdtempSync(join(scratch, 'plugin-'))
  const folder = join(dir, 'skills', skill.name)
  mkdirSync(folder, { recursive: true })
  writeFileSync(join(folder, 'SKILL.md'), skill.text)
  if (skill.record !== undefined && skill.record !== false) {
    const hash = createHash('sha256')
      .update(skill.record === 'wrong' ? 'other' : skill.text)
      .digest('hex')
    writeFileSync(
      join(folder, 'authoring.json'),
      JSON.stringify({ lane: 'full', content_hash: `sha256:${hash}` }),
    )
  }
  return dir
}

const problemsOf = (pluginDir: string): Promise<string[]> =>
  build.skillProblems({ pluginDir, toolNames: ['project_status'] })

// @obligation AC-96
void test('AC-96 (PI-23): a skill with no authoring record, or a record for other text, is a problem', async () => {
  const none = await problemsOf(pluginWith({ name: 'guide', text: 'Use `project_status`.' }))
  assert.match(none.join('\n'), /no authoring record/u)
  const wrong = await problemsOf(pluginWith({ name: 'guide', text: 'x', record: 'wrong' }))
  assert.match(wrong.join('\n'), /no authoring record/u)
  assert.deepEqual(await problemsOf(pluginWith({ name: 'guide', text: 'x', record: true })), [])
})

// @obligation AC-96
void test('AC-96 (PI-23): an agent definition folder is a problem', async () => {
  const dir = pluginWith({ name: 'guide', text: 'x', record: true })
  mkdirSync(join(dir, 'agents'))
  assert.match((await problemsOf(dir)).join('\n'), /no agents folder/u)
})

// @obligation AC-97
void test('AC-97 (PI-23): a skill naming a tool not in tools/list fails, a listed tool passes', async () => {
  const absent = await problemsOf(
    pluginWith({ name: 'guide', text: 'Use `case_list`.', record: true }),
  )
  assert.match(absent.join('\n'), /case_list is not in tools\/list/u)
  const listed = await problemsOf(
    pluginWith({ name: 'guide', text: 'Use `project_status`.', record: true }),
  )
  assert.deepEqual(listed, [])
})

// @obligation AC-98
void test('AC-98 (PI-23): the source plugin has at most one skill and none for pin filling, keep-awake or I29', async () => {
  const { readdirSync } = await import('node:fs')
  const folders = readdirSync(join(repo, 'plugins/baori/skills'), { withFileTypes: true }).filter(
    (one) => one.isDirectory(),
  )
  assert.ok(folders.length <= 1)
  assert.deepEqual(
    folders.filter((one) => /pin|keep-awake|i29|north-star/u.test(one.name)),
    [],
  )
  const two = pluginWith({ name: 'guide', text: 'x', record: true })
  mkdirSync(join(two, 'skills', 'keep-awake'))
  const problems = (await problemsOf(two)).join('\n')
  assert.match(problems, /more than the one guide skill/u)
  assert.match(problems, /no skill/u)
})
