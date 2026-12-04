import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import {
  build,
  type BuildOptions,
  fakePackages,
  packStandIn,
  pinFileOf,
  pinOf,
  repo,
} from './plugin-build/harness.js'

// @obligation AC-803 (P2-02): the copied MCP server starts and answers; proven in plugin-build-mcp.test.ts, since this file is at the line cap.
interface SweepHook {
  sweepLine(
    root: string,
    load: () => Promise<{ sweepErased(root: string): Promise<string[]> }>,
  ): Promise<string>
}

const hookFile = '../plugins/baori/hooks/erase-sweep.mjs'
const unpackModule = '../plugins/build/unpack.mjs'
const scratch = mkdtempSync(join(tmpdir(), 'plugin-build-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

let tarball: string, pin: ReturnType<typeof pinOf>
before(() => {
  tarball = packStandIn(scratch)
  pin = pinOf(tarball)
})
const goodPin = (): string => pinFileOf(scratch, pin)
const out = (): string => mkdtempSync(join(scratch, 'out-'))
interface Doc {
  version: string
  bundled: { paqad: { version: string; fingerprint: string; integrity: string }; stand_in: boolean }
  mcpServers: Record<string, unknown>
  hooks: Record<string, { hooks: { command: string }[] }[]>
}
const readOut = (dir: string, file: string): Doc =>
  JSON.parse(readFileSync(join(dir, file), 'utf8')) as Doc

const optionsOf = (extra: Partial<BuildOptions> = {}): BuildOptions => ({
  tarball,
  outDir: out(),
  pinFile: goodPin(),
  packagesDir: fakePackages(scratch),
  standIn: true,
  ...extra,
})

async function built(extra: Partial<BuildOptions> = {}): Promise<string> {
  const options = optionsOf(extra)
  await build.buildPlugin(options)
  return options.outDir
}

/** The build is refused with the message and leaves an outDir holding a marker file, with no host folder. */
async function refusedUntouched(extra: Partial<BuildOptions>, message: RegExp): Promise<void> {
  const options = optionsOf(extra)
  writeFileSync(join(options.outDir, 'kept.txt'), 'kept')
  await assert.rejects(build.buildPlugin(options), message)
  assert.deepEqual(readdirSync(options.outDir), ['kept.txt'])
}

// @obligation AC-92
// @obligation AC-20
void test('AC-92 (PI-23): the built manifest records the Paqad version and fingerprint, for both hosts', async () => {
  const dir = await built()
  const manifests: [string, string][] = [
    ['claude-code', '.claude-plugin/plugin.json'],
    ['codex', '.codex-plugin/plugin.json'],
  ]
  for (const [host, file] of manifests) {
    const manifest = readOut(join(dir, host), file)
    assert.equal(manifest.bundled.paqad.version, '0.0.0-stand-in')
    assert.equal(manifest.bundled.paqad.fingerprint, pin.fingerprint)
    assert.equal(manifest.bundled.paqad.integrity, pin.integrity)
    assert.equal(manifest.version, '1.2.3')
  }
})

// @obligation AC-93
void test('AC-93 (PI-23): a stand-in whose fingerprint or version does not match the pin is refused', async () => {
  const wrong = (changed: object): Partial<BuildOptions> => ({
    pinFile: pinFileOf(scratch, { ...pin, ...changed }),
  })
  await assert.rejects(
    build.buildPlugin(optionsOf(wrong({ fingerprint: 'sha256:00' }))),
    /fingerprint/u,
  )
  await assert.rejects(build.buildPlugin(optionsOf(wrong({ version: '9.9.9' }))), /pin is 9\.9\.9/u)
  await assert.rejects(
    build.buildPlugin(optionsOf({ pinFile: pinFileOf(scratch, { version: '', fingerprint: '' }) })),
    /pin is empty/u,
  )
})

// @obligation AC-3
void test('AC-3: a tarball whose bytes or tree differ from the pin is refused and writes neither host folder', async () => {
  const other = packStandIn(scratch, (dir) => {
    writeFileSync(join(dir, 'dist/cli/index.js'), '// changed\n')
  })
  await refusedUntouched({ tarball: other }, /sha512 .* is not the pinned integrity/u)
  const samePrint = { ...pin, integrity: pinOf(other).integrity }
  await refusedUntouched(
    { tarball: other, pinFile: pinFileOf(scratch, samePrint) },
    /fingerprint .* is not the pin/u,
  )
})

// @obligation AC-3
void test('the shipped pin is a released version with its npm integrity and a sha256 fingerprint', () => {
  const shipped = JSON.parse(
    readFileSync(join(repo, 'plugins/baori/paqad-pin.json'), 'utf8'),
  ) as typeof pin
  assert.match(shipped.version, /^\d+\.\d+\.\d+$/u)
  assert.match(shipped.integrity, /^sha512-[A-Za-z0-9+/]{86}==$/u)
  assert.match(shipped.fingerprint, /^sha256:[0-9a-f]{64}$/u)
  const note = readFileSync(join(repo, 'plugins/baori/paqad-pin.md'), 'utf8')
  assert.ok(note.includes(shipped.integrity))
  assert.ok(note.includes(shipped.fingerprint))
  assert.ok(note.includes(`- Version: \`${shipped.version}\``))
})

// @obligation AC-3
void test('the real build refuses the stand-in even with a matching tree', async () => {
  await refusedUntouched({ standIn: false }, /stand-in for tests/u)
})

// @obligation AC-4
void test('a pinned Paqad that is not the paqad-ai package is refused, not skipped', async () => {
  const renamed = packStandIn(scratch, (dir) => {
    writeFileSync(join(dir, 'package.json'), '{"name":"other","version":"0.0.0-stand-in"}')
  })
  await refusedUntouched(
    {
      tarball: renamed,
      pinFile: pinFileOf(scratch, { ...pin, integrity: pinOf(renamed).integrity }),
    },
    /not paqad-ai/u,
  )
})

// @obligation AC-93
void test('AC-93 (PI-23): a changed Paqad file changes the fingerprint and is refused', async () => {
  const changed = packStandIn(scratch, (dir) => {
    writeFileSync(join(dir, 'runtime/hooks/stage-agent-start.mjs'), '// changed\n')
  })
  const pinned = { ...pin, integrity: pinOf(changed).integrity }
  await refusedUntouched({ tarball: changed, pinFile: pinFileOf(scratch, pinned) }, /fingerprint/u)
})

// @obligation AC-93
void test('AC-93 (PI-23): the stand-in package fingerprint is the computed one and survives packing', async () => {
  const dir = mkdtempSync(join(scratch, 'unpacked-'))
  const { unpackTarball } = (await import(unpackModule)) as {
    unpackTarball: (tarballPath: string, destDir: string) => Promise<string>
  }
  assert.equal(build.treeFingerprint(await unpackTarball(tarball, dir)), pin.fingerprint)
})

// @obligation AC-93
// @obligation AC-4
void test('AC-93 (PI-23): a tool list or a document that breaks the standard or the shape is refused', async () => {
  const shapesFile = join(scratch, 'shapes.json')
  const shapes = JSON.parse(
    readFileSync(join(repo, 'plugins/baori/paqad-shapes.json'), 'utf8'),
  ) as {
    package_files: { file: string; shape: string }[]
  }
  shapes.package_files = [{ file: 'package.json', shape: 'stage-record' }]
  writeFileSync(shapesFile, JSON.stringify(shapes))
  await refusedUntouched(
    { toolList: ['paqad_status', 'project_status'], shapesFile },
    /name-shape paqad_status[^]*package\.json/u,
  )
})

// @obligation AC-22
void test('AC-22: an output that carries an optional engine is refused naming it, and nothing is written', async () => {
  const packagesDir = fakePackages(scratch)
  mkdirSync(join(packagesDir, 'mcp/dist/node_modules/openai'), { recursive: true })
  writeFileSync(join(packagesDir, 'mcp/dist/node_modules/openai/index.js'), '')
  await refusedUntouched({ packagesDir }, /claude-code: carries openai[^]*codex: carries openai/u)
})

// @obligation AC-10
void test('AC-10: a planted paqad: name in a built copy refuses the build, naming the file', async () => {
  const pluginDir = mkdtempSync(join(scratch, 'plugin-src-'))
  cpSync(join(repo, 'plugins/baori'), pluginDir, { recursive: true })
  const manifest = JSON.parse(readFileSync(join(pluginDir, 'plugin.json'), 'utf8')) as Record<
    string,
    unknown
  >
  manifest.description = 'Run paqad:review before you ship.'
  writeFileSync(join(pluginDir, 'plugin.json'), JSON.stringify(manifest))
  await refusedUntouched(
    { pluginDir },
    /claude-code\/\.claude-plugin\/plugin\.json:\d+: [^\n]*paqad:review/u,
  )
})

// @obligation AC-94
void test('AC-94 (PI-23): the built bundle lists no stand-in fixture path and the source names none', async () => {
  const dir = await built()
  for (const host of ['claude-code', 'codex']) {
    const files: string[] = build.builtFiles(join(dir, host))
    assert.ok(files.length > 0)
    assert.deepEqual(
      files.filter((file) => /paqad-stand-in|paqad-package|__fixtures__|stand-in\.txt/u.test(file)),
      [],
    )
  }
  const text = [
    readFileSync(join(repo, 'plugins/baori/plugin.json'), 'utf8'),
    readFileSync(join(repo, 'scripts/plugin-build.mjs'), 'utf8').replace(/^\/\/.*$/gmu, ''),
  ].join('\n')
  assert.ok(!/paqad-stand-in|paqad-package|__fixtures__/u.test(text))
  assert.equal(
    readOut(join(dir, 'claude-code'), '.claude-plugin/plugin.json').bundled.stand_in,
    true,
  )
})

// @obligation AC-95
// @obligation AC-11
void test('AC-95 (PI-23): one MCP server per product with no prefix, hooks call baori hook and baori band, the Codex copy has no agents folder', async () => {
  const outDir = await built()
  const dir = join(outDir, 'claude-code')
  const servers = readOut(dir, '.mcp.json').mcpServers
  assert.deepEqual(Object.keys(servers), ['baori'])
  for (const name of Object.keys(servers)) assert.ok(!/^(baori|paqad|egret)[_-]/u.test(name))
  const hooks = readOut(dir, 'hooks/hooks.json').hooks
  const commands = Object.values(hooks).flatMap((one) =>
    one.flatMap((entry) => entry.hooks.map((hook) => hook.command)),
  )
  assert.ok(commands.some((one) => one.endsWith('baori.js" hook:scrub')))
  assert.ok(commands.some((one) => one.endsWith('baori.js" band')))
  assert.ok(commands.some((one) => one.endsWith('hooks/erase-sweep.mjs"')))
  assert.ok(commands.some((one) => one.includes('${CLAUDE_PLUGIN_ROOT}/runtime/hooks/')))
  assert.ok(existsSync(join(dir, 'agents')))
  assert.ok(!existsSync(join(outDir, 'codex', 'agents')))
  assert.deepEqual(
    Object.keys(readOut(join(outDir, 'codex'), '.codex-plugin/plugin.json').mcpServers),
    ['baori'],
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
