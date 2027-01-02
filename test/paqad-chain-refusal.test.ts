// The chain runs the plugin build's checks on the Paqad it just pinned, and a refusal is the first thing its pull
// request says (issue 217). The package is the stand-in, the build is the real one, and nothing reaches the network.
import assert from 'node:assert/strict'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { appendFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative } from 'node:path'
import { after, test } from 'node:test'

import { parse } from 'yaml'

import {
  build,
  type BuildOptions,
  fakePackages,
  packStandIn,
  pinFileOf,
  pinOf,
  repo,
} from './plugin-build/harness.js'

type Env = Record<string, string>
type Fetch = (version: string, options: { notes: string; fingerprintOf: unknown }) => unknown
interface Deps {
  at: string
  publish: string[]
  fetch: Fetch
  build: (options: BuildOptions) => Promise<unknown>
  log: (text: string) => void
}
interface Reply {
  status: number
  stdout: string
  stderr: string
}

const chainPath = '../scripts/paqad-chain/chain.mjs'
const refusalPath = '../scripts/paqad-chain/refusal.mjs'
const pullRequestPath = '../scripts/paqad-chain/pull-request.mjs'
const pinPath = '../scripts/paqad-chain/pin.mjs'
const commonPath = '../plugins/build/common.mjs'
const { chainStep } = (await import(chainPath)) as {
  chainStep: (env: Env, deps: Deps) => Promise<{ action: string }>
}
const { oneSafeLine } = (await import(refusalPath)) as { oneSafeLine: (text: string) => string }
const { main } = (await import(pullRequestPath)) as {
  main: (
    env: Env,
    exec: (command: string, args: string[]) => Reply,
    log: { log: (m: string) => void; error: (m: string) => void },
  ) => number
}
const { releaseFromTarball } = (await import(pinPath)) as {
  releaseFromTarball: (tarball: string, options: unknown) => Promise<unknown>
}
const { PluginBuildError } = (await import(commonPath)) as {
  PluginBuildError: new (text: string) => Error
}

const VERSION = '1.138.0'
const HEADING = '## Needs a change before merge'
const scratch = mkdtempSync(join(tmpdir(), 'baori-chain-refusal-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

/** A small repository: the files the chain changes, with the pin at 1.137.0 and one published package. */
function smallRepo(): string {
  const at = mkdtempSync(join(scratch, 'repo-'))
  const put = (file: string, text: string): void => {
    mkdirSync(dirname(join(at, file)), { recursive: true })
    writeFileSync(join(at, file), text)
  }
  const pin = { version: '1.137.0', integrity: 'sha512-old', fingerprint: 'sha256:old' }
  put('plugins/baori/paqad-pin.json', JSON.stringify(pin))
  put(
    'plugins/baori/paqad-pin.md',
    '- Version: `1`\n- Integrity: `1`\n- Fingerprint: `1`\nnpm view paqad-ai@1.137.0 dist.integrity\n',
  )
  put(
    'packages/baori/src/create/paqad-version.ts',
    "export const BUNDLED_PAQAD_VERSION = '1.137.0'\n",
  )
  put('packages/baori/package.json', JSON.stringify({ name: 'baori', version: '1.2.3' }))
  put('verified-packages.json', JSON.stringify({ packages: [] }))
  return at
}

/** The stand-in package at the version the chain is sent, packed after `edit`. */
const packed = (edit: (dir: string) => void = () => undefined): string =>
  packStandIn(scratch, (dir) => {
    const file = join(dir, 'package.json')
    writeFileSync(file, readFileSync(file, 'utf8').replace('0.0.0-stand-in', VERSION))
    edit(dir)
  })

/** Ships one more agent, which the stage list does not name. */
const withStranger = (dir: string): void => {
  const agents = 'runtime/claude-plugin/agents'
  cpSync(join(dir, agents, 'paqad-checks.md'), join(dir, agents, 'paqad-stranger.md'))
  const file = join(dir, '.claude-plugin/plugin.json')
  const manifest = JSON.parse(readFileSync(file, 'utf8')) as { agents: string[] }
  manifest.agents.push(`./${agents}/paqad-stranger.md`)
  writeFileSync(file, JSON.stringify(manifest))
}

/** Runs the chain step as the release job does. `building` takes the place of the real build when it is given. */
async function runStep(options: {
  tarball: string
  env?: Env
  building?: (options: BuildOptions) => Promise<unknown>
}) {
  const at = smallRepo()
  const output = join(at, 'github-output')
  writeFileSync(output, '')
  const fetched: string[] = []
  const builds: BuildOptions[] = []
  const logged: string[] = []
  const real = (one: BuildOptions): Promise<unknown> =>
    build.buildPlugin({ ...one, standIn: true, packagesDir: fakePackages(scratch) })
  const env = {
    GITHUB_EVENT_NAME: 'repository_dispatch',
    DRY_RUN: 'false',
    PAQAD_VERSION: VERSION,
    PAQAD_NOTES: 'Release type: patch',
    GITHUB_OUTPUT: output,
    ...options.env,
  }
  const deps: Deps = {
    at,
    publish: ['packages/baori'],
    fetch: (version, given) => {
      fetched.push(version)
      return releaseFromTarball(options.tarball, given)
    },
    build: (one) => {
      builds.push(one)
      return (options.building ?? real)(one)
    },
    log: (text) => logged.push(text),
  }
  const outcome = await chainStep(env, deps).then(
    () => undefined,
    (error: unknown) => error as Error,
  )
  return { at, builds, fetched, logged, outcome, text: readFileSync(output, 'utf8') }
}

/** The step outputs as the runner reads them: one name for each line. */
const outputsOf = (text: string): [string, string][] =>
  text
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => [line.slice(0, line.indexOf('=')), line.slice(line.indexOf('=') + 1)])
const outputOf = (text: string, name: string): string =>
  outputsOf(text).find(([one]) => one === name)?.[1] ?? 'missing'

/** Runs the pull request step on the outputs of the chain step and gives its exit code and the description. */
function openWith(text: string): { code: number; body: string } {
  let body = ''
  const exec = (command: string, args: string[]): Reply => {
    if (args[1] === 'create') body = args[args.indexOf('--body') + 1] ?? ''
    return { status: 0, stdout: command === 'gh' && args[1] === 'list' ? '[]' : '', stderr: '' }
  }
  const env = {
    PAQAD_VERSION: VERSION,
    NEXT: outputOf(text, 'next'),
    NOTE: outputOf(text, 'note'),
    FILES: outputOf(text, 'files'),
    REFUSAL: outputOf(text, 'refusal'),
  }
  const code = main(env, exec, { log: () => undefined, error: () => undefined })
  return { code, body }
}
const USUAL =
  'Includes Paqad 1.138.0, patch changes\n\nSigner: no earlier v* tag was found, so review every file of packages/signer before you merge.'

void test('AC-23: the chain builds from the tarball it fetched, in a scratch folder', async () => {
  const tarball = packed()
  const seen: string[] = []
  const ran = await runStep({
    tarball,
    building: async (one) => {
      const at = dirname(dirname(dirname(one.pinFile ?? '')))
      seen.push(
        (JSON.parse(readFileSync(one.pinFile ?? '', 'utf8')) as { version: string }).version,
      )
      seen.push(
        /1\.2\.\d/.exec(readFileSync(join(at, 'packages/baori/package.json'), 'utf8'))?.[0] ?? '',
      )
      await build.buildPlugin({ ...one, standIn: true, packagesDir: fakePackages(scratch) })
      seen.push(existsSync(join(one.outDir, 'claude-code')) ? 'built' : 'nothing')
    },
  })
  assert.equal(ran.outcome, undefined)
  assert.deepEqual(seen, [VERSION, '1.2.4', 'built'], 'after the pin and the bump')
  assert.deepEqual(ran.fetched, [VERSION])
  assert.equal(ran.builds.length, 1)
  const [one] = ran.builds
  assert.equal(one?.tarball, tarball)
  assert.deepEqual(one.hosts, ['claude-code'])
  for (const inside of [repo, ran.at]) assert.match(relative(inside, one.outDir), /^\.\./)
  assert.ok(!relative(tmpdir(), one.outDir).startsWith('..'))
  assert.ok(!existsSync(one.outDir) && !existsSync(dirname(one.outDir)))
})

void test('AC-24: a refused build opens the pull request and says what to change first', async () => {
  const ran = await runStep({ tarball: packed(withStranger) })
  assert.equal(ran.outcome, undefined)
  const refusal = outputOf(ran.text, 'refusal')
  assert.match(refusal, /paqad-stranger/)
  assert.match(refusal, /plugins\/build\/rebrand\.mjs/)
  assert.ok(
    !existsSync(dirname(ran.builds[0]?.outDir ?? '')),
    'the folder goes after a refusal too',
  )
  const opened = openWith(ran.text)
  assert.equal(opened.code, 0)
  assert.equal(opened.body, `${HEADING}\n\n\`${refusal}\`\n\n${USUAL}`)
})

void test('AC-25: a passing build changes nothing in the description and another error ends red', async () => {
  const passed = await runStep({ tarball: packed() })
  assert.equal(passed.outcome, undefined)
  assert.equal(outputOf(passed.text, 'refusal'), '')
  assert.deepEqual(openWith(passed.text), { code: 0, body: USUAL })
  const broken = await runStep({
    tarball: packed(),
    building: () => Promise.reject(new TypeError('the disk is full')),
  })
  assert.match(broken.outcome?.message ?? '', /the disk is full/)
  assert.equal(broken.text, '')
  assert.ok(!existsSync(dirname(broken.builds[0]?.outDir ?? '')))
  const hostile = await runStep({
    tarball: packed(),
    building: () => Promise.reject(new SyntaxError('Unexpected token\n::stop-commands::x')),
  })
  const message = hostile.outcome?.message ?? ''
  assert.match(message, /Unexpected token/)
  assert.doesNotMatch(message, /\n|::/, 'the log of the job gets no command from a package')
})

void test('AC-26: text of a package adds no output and reaches no shell', async () => {
  const hostile = `agent\r\nfiles=x\u2028\u0085a::error::b ##[error] ####[c ::::d \`gh\` $(id) \u001b[31m${'x'.repeat(5000)}`
  const ran = await runStep({
    tarball: packed(),
    building: () => Promise.reject(new PluginBuildError(hostile)),
  })
  assert.equal(ran.outcome, undefined)
  assert.deepEqual(
    outputsOf(ran.text).map(([name]) => name),
    ['action', 'next', 'note', 'files', 'refusal'],
  )
  const refusal = outputOf(ran.text, 'refusal')
  assert.equal(refusal.length, 1000)
  assert.doesNotMatch(refusal, /[\p{Cc}\u2028\u2029`]|::|##\[/u)
  assert.ok(refusal.startsWith("agent files=x a:error:b [error] [c :d 'gh' $(id) "), refusal)
  for (const text of ran.logged) assert.doesNotMatch(text, /::|##\[/)
  assert.equal(oneSafeLine('- one\n- two\n\n'), '- one - two')
  assert.notEqual(oneSafeLine(' \n '), '', 'a refusal with no words still counts as one')
  const workflow = parse(readFileSync(join(repo, '.github/workflows/paqad-chain.yml'), 'utf8')) as {
    jobs: { release: { steps: { run?: string; env?: Env }[] } }
  }
  const step = workflow.jobs.release.steps.at(-1)
  assert.equal(step?.run, 'node scripts/paqad-chain/pull-request.mjs')
  assert.equal(step.env?.REFUSAL, '${{ steps.chain.outputs.refusal }}')
})

void test("AC-27: the chain's build runs no module of the package", async () => {
  const marker = join(mkdtempSync(join(scratch, 'marker-')), 'loaded')
  let packageDir = ''
  const tarball = packed((dir) => {
    packageDir = dir
    appendFileSync(
      join(dir, 'dist/plugin/manifest-build.js'),
      `\nimport { writeFileSync } from 'node:fs'\nwriteFileSync(${JSON.stringify(marker)}, '')\n`,
    )
  })
  const ran = await runStep({ tarball })
  assert.equal(ran.outcome, undefined)
  assert.equal(outputOf(ran.text, 'refusal'), '')
  assert.ok(!existsSync(marker))
  await build.buildPlugin({
    tarball,
    outDir: join(mkdtempSync(join(scratch, 'out-')), 'plugin'),
    pinFile: pinFileOf(scratch, pinOf(tarball, packageDir, VERSION)),
    packagesDir: fakePackages(scratch),
    standIn: true,
  })
  assert.ok(existsSync(marker), 'the Codex copy is the one that runs it')
})

void test('AC-28: a dry run and a run with nothing to do build nothing', async () => {
  const tarball = packed(withStranger)
  const runs: Env[] = [
    { DRY_RUN: 'true' },
    { GITHUB_EVENT_NAME: 'workflow_dispatch' },
    { PAQAD_VERSION: '1.137.0' },
    { PAQAD_VERSION: '1.136.1' },
  ]
  for (const env of runs) {
    const ran = await runStep({ tarball, env })
    assert.equal(ran.outcome, undefined)
    assert.equal(ran.builds.length, 0, JSON.stringify(env))
    assert.equal(outputOf(ran.text, 'refusal'), '')
  }
})
