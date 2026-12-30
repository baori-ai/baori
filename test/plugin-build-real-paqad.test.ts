import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, test } from 'node:test'
import { bundleFile } from '../packages/baori/src/create/bundle-file.js'
import { build, repo } from './plugin-build/harness.js'

type Json = Record<string, unknown>
interface Checks {
  nameProblems(dir: string): string[]
  engineProblems(dir: string): string[]
  bundledProblems(options: { outDir: string }): string[]
}

const pinned = (
  JSON.parse(readFileSync(join(repo, 'plugins/baori/paqad-pin.json'), 'utf8')) as {
    version: string
  }
).version
const tarball = process.env.BAORI_PAQAD_TARBALL ?? process.env.BAORI_PAQAD_PACKAGE ?? ''

/**
 * The gate for the real bundle, which the plugins job of checks.yml runs: builds both hosts from the real paqad-ai tarball, then runs
 * the built Claude Code session start the way Claude Code would, from the plugin cache path, in a temp project
 * with a fake HOME. Opt in with BAORI_PAQAD_TARBALL=<path to the pinned tarball> (npm pack paqad-ai@<pinned version>
 * --ignore-scripts); the packages must be built first. Nothing here reaches the network.
 * Why the real-tarball run is off, or nothing when it runs.
 */
export function realPaqadOff(
  env: Readonly<Record<string, string | undefined>>,
): string | undefined {
  const given = env.BAORI_PAQAD_TARBALL ?? env.BAORI_PAQAD_PACKAGE ?? ''
  return given === ''
    ? `the real paqad-ai run is off: set BAORI_PAQAD_TARBALL to the real paqad-ai ${pinned} tarball (npm pack paqad-ai@${pinned} --ignore-scripts)`
    : undefined
}
const off = realPaqadOff(process.env)

// @obligation AC-20
void test('AC-20 the real paqad-ai run is opt-in and says what to set when it is off', (t) => {
  assert.match(realPaqadOff({}) ?? '', /set BAORI_PAQAD_TARBALL/u)
  assert.equal(realPaqadOff({ BAORI_PAQAD_TARBALL: '/x.tgz' }), undefined)
  assert.equal(realPaqadOff({ BAORI_PAQAD_PACKAGE: '/x' }), undefined)
  if (off !== undefined) t.diagnostic(off)
})

const home = mkdtempSync(join(tmpdir(), 'real-paqad-'))
const locked: string[] = []
after(() => {
  for (const dir of locked) chmodSync(dir, 0o755)
  rmSync(home, { recursive: true, force: true })
})

const json = (file: string): Json => JSON.parse(readFileSync(file, 'utf8')) as Json
const checksOf = async (): Promise<Checks> => {
  const at = '../plugins/build'
  return {
    ...((await import(`${at}/names.mjs`)) as Pick<Checks, 'nameProblems'>),
    ...((await import(`${at}/unpack.mjs`)) as Pick<Checks, 'engineProblems'>),
    ...((await import(`${at}/skills.mjs`)) as Pick<Checks, 'bundledProblems'>),
  }
}

function matchersOf(hooksFile: string): string[] {
  const hooks = json(hooksFile).hooks as Record<string, { matcher?: string }[]>
  return Object.values(hooks).flatMap((list) => list.flatMap((one) => one.matcher ?? []))
}

/** The one SessionStart command that runs the bundle sync and then Paqad's session start. */
function sessionCommand(hooksFile: string): string {
  const hooks = json(hooksFile).hooks as Record<string, { hooks: { command: string }[] }[]>
  const commands = (hooks.SessionStart ?? []).flatMap((one) =>
    one.hooks.map((hook) => hook.command),
  )
  const found = commands.filter((one) => one.includes('bundle-version.mjs'))
  assert.equal(found.length, 1)
  assert.ok(!commands.some((one) => one.includes('plugin-session-start.mjs')))
  return found[0] ?? ''
}

interface Session {
  root: string
  data: string
  project: string
  command: string
}

/** Runs the SessionStart command through a shell, with the env Claude Code gives a plugin hook and nothing else. */
function start(session: Session, id: string): { stdout: string; stderr: string } {
  const run = spawnSync('/bin/sh', ['-c', session.command], {
    cwd: session.project,
    input: JSON.stringify({
      session_id: id,
      cwd: session.project,
      hook_event_name: 'SessionStart',
      source: 'startup',
    }),
    encoding: 'utf8',
    env: {
      PATH: `${dirname(process.execPath)}:/usr/bin:/bin`,
      HOME: home,
      CLAUDE_CONFIG_DIR: join(home, '.claude'),
      CLAUDE_PLUGIN_ROOT: session.root,
      CLAUDE_PLUGIN_DATA: session.data,
      CLAUDE_PROJECT_DIR: session.project,
      HTTP_PROXY: 'http://127.0.0.1:9',
      HTTPS_PROXY: 'http://127.0.0.1:9',
      npm_config_offline: 'true',
    },
  })
  assert.equal(run.status, 0, run.stderr)
  return { stdout: run.stdout, stderr: run.stderr }
}

const minimumIn = (project: string): string | undefined =>
  /^[ \t]+minimum_version:[ \t]*(\S+)/mu.exec(
    readFileSync(join(project, '.paqad/configs/paqad.yaml'), 'utf8'),
  )?.[1]

/** The built Claude Code copy placed where Claude Code installs it, and an onboarded project that names Baori. */
function installed(outDir: string, baoriVersion: string): Session {
  const root = join(home, '.claude/plugins/cache/eliyce/baori', baoriVersion)
  cpSync(join(outDir, 'claude-code'), root, { recursive: true })
  const data = join(home, '.claude/plugins/data/baori-eliyce')
  const project = join(home, 'project')
  mkdirSync(join(project, '.paqad/configs'), { recursive: true })
  writeFileSync(join(project, '.paqad/configs/bundle.yaml'), bundleFile('1.134.0').text)
  writeFileSync(
    join(project, '.paqad/framework-path.txt'),
    '~/.paqad-ai/bundles/baori-eliyce/current\n',
  )
  const command = sessionCommand(join(root, 'hooks/hooks.json'))
  return { root, data, project, command }
}

// @obligation AC-20
// @obligation AC-22
if (off === undefined)
  void test("AC-20 AC-22: the real paqad-ai tarball builds both hosts under Baori's name with no engine", async () => {
    const outDir = join(home, 'out')
    const built = await build.buildPlugin({ tarball, outDir })
    const pin = json(join(repo, 'plugins/baori/paqad-pin.json'))
    const checks = await checksOf()
    for (const host of ['claude-code', 'codex']) {
      const dir = join(outDir, host)
      assert.deepEqual(checks.nameProblems(dir), [])
      assert.deepEqual(checks.engineProblems(dir), [])
      assert.equal(json(join(dir, 'package.json')).version, pin.version)
      const matchers = matchersOf(join(dir, 'hooks/hooks.json'))
      assert.ok(
        matchers.some((one) => one.includes('^(baori:)?baori-')),
        host,
      )
      assert.ok(!matchers.some((one) => one.includes('paqad')), host)
    }
    assert.deepEqual(checks.bundledProblems({ outDir }), [])
    assert.equal(
      (json(join(outDir, 'claude-code/.claude-plugin/plugin.json')).bundled as Json).stand_in,
      false,
    )
    const session = installed(outDir, built.version)

    const first = start(session, 's-1')
    assert.ok(
      readFileSync(join(session.project, '.paqad/configs/bundle.yaml'), 'utf8')
        .split('\n')
        .includes(`managed_version: ${pinned}`),
    )
    assert.equal(minimumIn(session.project), pinned)
    assert.match(first.stdout, /Baori manages the engine version/u)
    assert.ok(!existsSync(join(session.project, '.paqad/locks/update.lock')), 'no self-update')
    assert.doesNotMatch(first.stdout, /Checks are off/u)

    const paqadYaml = join(session.project, '.paqad/configs/paqad.yaml')
    writeFileSync(
      paqadYaml,
      readFileSync(paqadYaml, 'utf8').replace(/minimum_version: \S+/u, 'minimum_version: 1.0.0'),
    )
    const edited = start(session, 's-2')
      .stdout.split('\n')
      .filter((line) => line.includes('minimum_version'))
    assert.deepEqual(edited, [
      `Baori manages the engine version: updates.minimum_version was 1.0.0, reset to ${pinned}.`,
    ])
    assert.equal(minimumIn(session.project), pinned)
    assert.doesNotMatch(start(session, 's-3').stdout, /minimum_version/u)
    assert.ok(!existsSync(join(session.project, '.paqad/locks/update.lock')), 'no self-update')

    rmSync(join(session.data, 'runtime'), { recursive: true, force: true })
    for (const dir of [session.data, join(home, '.paqad-ai/bundles/baori-eliyce')]) {
      chmodSync(dir, 0o555)
      locked.push(dir)
    }
    assert.match(
      start(session, 's-4').stdout,
      /Checks are off: Baori missing\. Install or turn on the Baori plugin/u,
    )
  })
