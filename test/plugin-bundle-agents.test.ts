// The stage list of the plugin build (STAGE_AGENTS in plugins/build/rebrand.mjs): it knows Paqad's choice finder, and
// it refuses an agent it does not name instead of learning it (issue 217).
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { build, fakePackages, packStandIn, pinFileOf, pinOf } from './plugin-build/harness.js'

const AGENTS = 'runtime/claude-plugin/agents'
const HOOKS = 'runtime/claude-plugin/hooks.json'
const MANIFEST = '.claude-plugin/plugin.json'
const PLAIN = '(planning|checks)$'

const rebrandModule = '../plugins/build/rebrand.mjs'
const { STAGE_AGENTS } = (await import(rebrandModule)) as { STAGE_AGENTS: readonly string[] }

const scratch = mkdtempSync(join(tmpdir(), 'plugin-bundle-agents-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

/** The stand-in package with one more agent: its file, its line in the manifest and its name in the hook matcher. */
function addAgent(dir: string, name: string): void {
  const file = `paqad-${name}.md`
  const model = readFileSync(join(dir, AGENTS, 'paqad-checks.md'), 'utf8')
  writeFileSync(join(dir, AGENTS, file), model.replaceAll('paqad-checks', `paqad-${name}`))
  const manifest = JSON.parse(readFileSync(join(dir, MANIFEST), 'utf8')) as { agents?: string[] }
  if (manifest.agents !== undefined) {
    manifest.agents.push(`./${AGENTS}/${file}`)
    writeFileSync(join(dir, MANIFEST), JSON.stringify(manifest))
  }
  const hooks = readFileSync(join(dir, HOOKS), 'utf8')
  assert.ok(hooks.includes(PLAIN))
  writeFileSync(join(dir, HOOKS), hooks.replace(PLAIN, `(planning|checks|${name})$`))
}

/** Builds both hosts from the stand-in, with `agent` added when one is given, into a folder that it returns. */
async function buildWith(agent?: string): Promise<string> {
  let packageDir = ''
  const tarball = packStandIn(scratch, (dir) => {
    if (agent !== undefined) addAgent(dir, agent)
    packageDir = dir
  })
  const outDir = join(mkdtempSync(join(scratch, 'out-')), 'plugin')
  lastOut = outDir
  await build.buildPlugin({
    tarball,
    outDir,
    pinFile: pinFileOf(scratch, pinOf(tarball, packageDir)),
    packagesDir: fakePackages(scratch),
    standIn: true,
  })
  return outDir
}
let lastOut = ''

const hooksOf = (outDir: string, host: string): string =>
  readFileSync(join(outDir, host, 'hooks/hooks.json'), 'utf8')

void test('AC-21: a package with the choice finder builds for both hosts, and one without it still builds', async () => {
  const withIt = await buildWith('choice-finder')
  const agent = readFileSync(join(withIt, 'claude-code/agents/baori-choice-finder.md'), 'utf8')
  assert.match(agent, /^name: baori-choice-finder$/mu)
  const manifest = readFileSync(join(withIt, 'claude-code/.claude-plugin/plugin.json'), 'utf8')
  assert.ok(manifest.includes('./agents/baori-choice-finder.md'))
  for (const host of ['claude-code', 'codex'])
    assert.ok(
      hooksOf(withIt, host).includes('^(baori:)?baori-(planning|checks|choice-finder)$'),
      host,
    )
  const without = await buildWith()
  assert.ok(!existsSync(join(without, 'claude-code/agents/baori-choice-finder.md')))
  for (const host of ['claude-code', 'codex'])
    assert.ok(hooksOf(without, host).includes('^(baori:)?baori-(planning|checks)$'), host)
})

void test('AC-22: an agent the list does not name is refused by name and never added', async () => {
  const before = [...STAGE_AGENTS]
  const source = readFileSync(join(import.meta.dirname, rebrandModule), 'utf8')
  for (const agent of ['stranger', 'choice-finder-two'])
    await assert.rejects(buildWith(agent), (error: unknown) => {
      assert.ok(error instanceof Error)
      assert.ok(error.message.includes(`paqad-${agent}`), error.message)
      assert.ok(error.message.includes('plugins/build/rebrand.mjs'), error.message)
      return true
    })
  assert.ok(!existsSync(lastOut), 'a refused build writes nothing')
  assert.deepEqual([...STAGE_AGENTS], before)
  assert.ok(Object.isFrozen(STAGE_AGENTS))
  assert.equal(readFileSync(join(import.meta.dirname, rebrandModule), 'utf8'), source)
})
