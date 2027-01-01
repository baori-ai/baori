// @obligation AC-50
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { pathToFileURL } from 'node:url'
import { build, fakePackages, packStandIn, pinFileOf, pinOf, repo } from './plugin-build/harness.js'

interface Hook {
  command: string
  commandWindows?: string
}
interface HooksFile {
  hooks: Record<string, { hooks: Hook[] }[]>
}
interface HooksApi {
  claudeHooks(input: { paqadHooks: unknown; source: unknown; root?: string }): HooksFile
  codexHooks(input: { paqadHooks: unknown; source: unknown; windowsRoot?: string }): HooksFile
}

const hooksModule = '../plugins/build/hooks.mjs'
const hooksApi = (await import(hooksModule)) as HooksApi
const scratch = mkdtempSync(join(tmpdir(), 'plugin-pin-hooks-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})
let tarball = ''
let pinFile = ''
before(() => {
  tarball = packStandIn(scratch)
  pinFile = pinFileOf(scratch, pinOf(tarball))
})

async function built(packagesDir = fakePackages(scratch)): Promise<string> {
  const outDir = mkdtempSync(join(scratch, 'out-'))
  await build.buildPlugin({ tarball, outDir, pinFile, packagesDir, standIn: true })
  return outDir
}
const own = (file: string): Hook[] =>
  Object.values((JSON.parse(readFileSync(file, 'utf8')) as HooksFile).hooks)
    .flatMap((entries) => entries.flatMap((entry) => entry.hooks))
    .filter(
      (hook) =>
        !hook.command.includes('/runtime/hooks/') && !hook.command.includes('bundle-version'),
    )

// @obligation AC-40
void test('AC-40 runtime/baori carries the pin and release key byte-equal to the package, and a package without one is refused', async () => {
  const packagesDir = fakePackages(scratch)
  const dir = join(await built(packagesDir), 'claude-code')
  for (const file of ['runtime-pin.json', 'release-key.pub'])
    assert.deepEqual(
      readFileSync(join(dir, 'runtime/baori', file)),
      readFileSync(join(packagesDir, 'baori', file)),
    )
  for (const file of ['runtime-pin.json', 'release-key.pub']) {
    const missing = fakePackages(scratch)
    rmSync(join(missing, 'baori', file))
    const outDir = mkdtempSync(join(scratch, 'refused-'))
    writeFileSync(join(outDir, 'kept.txt'), 'kept')
    await assert.rejects(
      build.buildPlugin({ tarball, outDir, pinFile, packagesDir: missing, standIn: true }),
      new RegExp(`has no ${file.replace('.', '\\.')}`, 'u'),
    )
    assert.deepEqual(readdirSync(outDir), ['kept.txt'])
  }
})

void test('AC-123: the plugin holds the examples made from their sources, with no earlier pack and never what one left', async () => {
  const shipped = (outDir: string) =>
    ['claude-code', 'codex'].map((host) =>
      readdirSync(join(outDir, host, 'runtime/baori/examples')).sort(),
    )
  const packagesDir = fakePackages(scratch)
  const baori = join(packagesDir, 'baori')
  const manifest = { name: 'baori', version: '1.2.3', files: ['bin', 'dist', 'examples'] }
  writeFileSync(join(baori, 'package.json'), JSON.stringify(manifest))
  const { examples } = (await import(
    pathToFileURL(join(repo, 'packages/baori/scripts/ship-examples.mjs')).href
  )) as { examples: string[] }
  assert.deepEqual(shipped(await built(packagesDir)), [examples, examples])
  mkdirSync(join(baori, 'examples/left-behind'), { recursive: true })
  const outDir = await built(packagesDir)
  assert.deepEqual(shipped(outDir), [examples, examples])
  const agents = join(outDir, 'codex/runtime/baori/examples/acme-shop/agents/package.json')
  const { dependencies } = JSON.parse(readFileSync(agents, 'utf8')) as {
    dependencies: Record<string, string>
  }
  assert.equal(dependencies.baori, '1.2.3')
})

// @obligation AC-41
void test('AC-41 every own hook quotes the plugin root in command and commandWindows, and one runs from a root with a space', async () => {
  const outDir = await built()
  const codex = own(join(outDir, 'codex/hooks/hooks.json'))
  assert.ok(codex.length >= 3)
  for (const hook of codex) {
    assert.match(hook.command, /^node "\$\{PLUGIN_ROOT\}\/[^"]+"/u)
    assert.match(hook.commandWindows ?? '', /^node "%PLUGIN_ROOT%\/[^"]+"/u)
  }
  const claude = own(join(outDir, 'claude-code/hooks/hooks.json'))
  for (const hook of claude) assert.match(hook.command, /^node "\$\{CLAUDE_PLUGIN_ROOT\}\/[^"]+"/u)
  const sweep = claude.find((hook) => hook.command.includes('erase-sweep'))
  const root = mkdtempSync(join(scratch, 'root with space-'))
  mkdirSync(join(root, 'hooks'))
  writeFileSync(join(root, 'hooks/erase-sweep.mjs'), "console.log('ran')\n")
  const run = spawnSync(sweep?.command.replace('${CLAUDE_PLUGIN_ROOT}', root) ?? 'false', {
    shell: true,
    encoding: 'utf8',
  })
  assert.equal(run.status, 0, run.stderr)
  assert.equal(run.stdout.trim(), 'ran')
})

// @obligation AC-42
void test('AC-42 unpack.mjs names codex-builder.mjs, and the hooks TD is closed with one What heading', () => {
  const header = readFileSync(join(repo, 'plugins/build/unpack.mjs'), 'utf8')
    .split('\n')
    .slice(0, 6)
    .join('\n')
  assert.match(header, /codex-builder\.mjs/u)
  assert.doesNotMatch(header, /hooks\.mjs/u)
  const td = readFileSync(
    join(repo, 'docs/instructions/tech-debt/TD-01M8RFT9D47N3J102FCRD95GCD.md'),
    'utf8',
  )
  assert.match(td, /^status: "closed"$/mu)
  assert.match(td, /^closed_reason: ".*01M8TRY4SAF4KDKFS74KZ3FQS9/mu)
  assert.equal(td.match(/^## What$/gmu)?.length, 1)
})

// @obligation AC-43
void test('AC-43 a plugin root with a quote, dollar sign, backtick or percent sign is refused and writes no hook', () => {
  const read = (file: string): unknown => JSON.parse(readFileSync(join(repo, file), 'utf8'))
  const paqadHooks = read('test/__fixtures__/paqad-package/runtime/claude-plugin/hooks.json')
  const source = read('plugins/baori/plugin.json')
  for (const root of ['/a"b', '/a$b', '/a`b', '/a%b'])
    assert.throws(() => hooksApi.claudeHooks({ paqadHooks, source, root }), /cannot quote safely/u)
  assert.throws(
    () => hooksApi.codexHooks({ paqadHooks, source, windowsRoot: 'C:\\a%b' }),
    /contains a percent sign/u,
  )
  const safe = hooksApi.claudeHooks({ paqadHooks, source, root: '/my plugin' })
  assert.ok(JSON.stringify(safe).includes('node \\"/my plugin/hooks/erase-sweep.mjs\\"'))
})
