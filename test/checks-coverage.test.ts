import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import {
  mappedPaths,
  PHASE_H_BAORI_FOLDERS,
  PHASE_H_GO_PACKAGES,
  PHASE_H_WORKSPACES,
  rootOf,
} from './phase-h/packages.js'
import { assertSigningCovered } from './tooling/signing-coverage.js'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const GATES = [
  'format:check',
  'lint',
  'lint:go',
  'typecheck',
  'rules',
  'knip',
  'duplicates',
  'test:tap',
  'build',
  'test:dockerproofs',
  'test:go',
]

interface Profile {
  readonly commands: Readonly<Record<string, string>>
}
interface Checks {
  readonly commands?: {
    readonly from_project_profile?: readonly string[]
    readonly extra?: Readonly<Record<string, string>>
  }
}

const profile = parse(read('.paqad/project-profile.yaml')) as Profile
const checks = parse(read('.paqad/configs/feature-development/checks.yaml')) as Checks

const ranByChecks = (): string[] => {
  const named = (checks.commands?.from_project_profile ?? []).map(
    (name) => profile.commands[name] ?? '',
  )
  return [...named, ...Object.values(checks.commands?.extra ?? {})]
}

void test('every gate script in package.json is one the checks stage runs', () => {
  const scripts = (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts
  const ran = ranByChecks()
  for (const gate of GATES) {
    assert.ok((scripts[gate] ?? '').length > 0, `package.json has no ${gate} script`)
    assert.ok(
      ran.some((command) => command.trim() === `npm run ${gate}`),
      `the checks stage does not run npm run ${gate}; add it to the project profile or checks.yaml`,
    )
  }
})

void test('every project profile command the checks stage names is mapped to a command', () => {
  for (const name of checks.commands?.from_project_profile ?? []) {
    assert.ok(
      (profile.commands[name] ?? '').trim().length > 0,
      `the project profile leaves ${name} empty`,
    )
  }
})

const NEW_WORKSPACES = ['packages/tokens', 'packages/stream-client']

const NEW_GO_PACKAGES = [
  'runtime/internal/drivers',
  'runtime/internal/drivers/drivertest',
  'runtime/internal/drivers/server',
  'runtime/internal/drivers/aws/call',
  'runtime/internal/drivers/aws/lambda',
  'runtime/internal/drivers/aws/apigw',
  'runtime/internal/drivers/aws/s3',
  'runtime/internal/drivers/aws/frontdesk',
  'runtime/internal/drivers/aws/secrets',
  'runtime/internal/drivers/aws/driver',
  'runtime/internal/drivers/aws/broadcast',
  'runtime/internal/imagesig',
  'runtime/internal/stream',
  'runtime/internal/stream/pages',
  'runtime/internal/stream/refs',
  'runtime/internal/stream/relay',
  'runtime/internal/stream/streamtest',
  'runtime/internal/stream/pusher',
  'runtime/internal/egret/apply',
  'runtime/internal/egret/engine',
  'runtime/internal/egret/observe',
  'runtime/internal/egret/enrolcode',
  'runtime/internal/egret/conformance',
  'runtime/internal/callers/stepup',
  'runtime/internal/callers/egret',
  'runtime/internal/store/sqlstore/stepuptable',
  'runtime/internal/server/guarded',
  'runtime/internal/mailconfirm',
  'runtime/internal/mailtext',
  'runtime/internal/peers',
  'runtime/cmd/deploy',
  'runtime/cmd/standinegret',
  'runtime/cmd/guard/framewire',
  'runtime/internal/store/sqlstore/linktable',
  'runtime/internal/store/sqlstore/gatetables',
]

interface Jscpd {
  readonly path: readonly string[]
  readonly ignore: readonly string[]
}

const workflows = (): Record<string, string> =>
  Object.fromEntries(
    readdirSync(join(root, '.github/workflows')).map((name) => [
      name,
      read(`.github/workflows/${name}`),
    ]),
  )

void test('AC-104: every new workspace and Go package is under knip, jscpd, rules and the coverage floor', () => {
  const pkg = JSON.parse(read('package.json')) as {
    workspaces: string[]
    scripts: Record<string, string>
  }
  const knip = JSON.parse(read('knip.json')) as { workspaces: Record<string, unknown> }
  const jscpd = JSON.parse(read('.jscpd.json')) as Jscpd
  for (const workspace of NEW_WORKSPACES) {
    assert.ok(pkg.workspaces.includes(workspace), `${workspace} is not a workspace`)
    assert.ok(knip.workspaces[workspace] !== undefined, `knip.json does not list ${workspace}`)
    assert.ok(jscpd.path.includes('packages'), 'jscpd does not read packages/')
  }
  assert.match(pkg.scripts['test:go'] ?? '', /go test .*\.\/\.\.\. .*go-coverage-floor\.mjs/)
  assert.match(pkg.scripts.rules ?? '', /scripts\/rules\.mjs/)
  assert.ok(jscpd.path.includes('runtime'), 'jscpd does not read runtime/')
  for (const dir of NEW_GO_PACKAGES) {
    assert.ok(existsSync(join(root, dir)), `${dir} does not exist`)
    const sources = readdirSync(join(root, dir)).filter((name) => name.endsWith('.go'))
    assert.ok(sources.length > 0, `${dir} holds no Go source`)
    assert.ok(
      !jscpd.ignore.some((pattern) => dir.startsWith(pattern.replace('/**', ''))),
      `jscpd leaves out ${dir}`,
    )
  }
})

/** @obligation AC-109 */
void test('AC: phase H packages are covered by every gate', () => {
  const knip = JSON.parse(read('knip.json')) as { workspaces: Record<string, unknown> }
  const jscpd = JSON.parse(read('.jscpd.json')) as Jscpd
  const pkg = JSON.parse(read('package.json')) as { workspaces: string[] }
  const mapped = mappedPaths(read)
  const covered = (dir: string): boolean =>
    mapped.some((path) => dir === path || dir.startsWith(`${path}/`))
  for (const workspace of PHASE_H_WORKSPACES) {
    assert.ok(pkg.workspaces.includes(workspace), `${workspace} is not a workspace`)
    assert.ok(knip.workspaces[workspace] !== undefined, `knip.json does not list ${workspace}`)
    assert.ok(jscpd.path.includes(rootOf(workspace)), `jscpd does not read ${rootOf(workspace)}/`)
    assert.ok(covered(workspace), `module-map.yml does not name ${workspace}`)
  }
  for (const dir of PHASE_H_BAORI_FOLDERS) {
    assert.ok(existsSync(join(root, dir)), `${dir} does not exist`)
    assert.ok(covered(dir), `module-map.yml does not cover ${dir}`)
  }
  const floor = read('scripts/go-coverage-floor.mjs')
  assert.match(floor, /GO_COVERAGE_FLOOR = 95/)
  assert.ok(!floor.includes("LEFT_OUT_DIRS = new Set(['runtime"), 'the floor leaves out runtime')
  for (const dir of PHASE_H_GO_PACKAGES) {
    assert.ok(existsSync(join(root, dir)), `${dir} does not exist`)
    const sources = readdirSync(join(root, dir)).filter((name) => name.endsWith('.go'))
    assert.ok(sources.length > 0, `${dir} holds no Go source`)
    assert.ok(
      !jscpd.ignore.some((pattern) => dir.startsWith(pattern.replace('/**', ''))),
      `jscpd leaves out ${dir}`,
    )
    assert.ok(
      mapped.some((path) => path !== 'runtime' && (dir === path || dir.startsWith(`${path}/`))),
      `module-map.yml names no feature for ${dir}`,
    )
  }
})

void test('AC-104: the contract pack job and the schema version guard are each guarded by a test', () => {
  const pack = workflows()['contract-pack.yml'] ?? ''
  assert.match(pack, /npm run contract:pack/)
  assert.ok(existsSync(join(root, 'test/contract-pack-workflow.test.ts')))
  assert.ok(existsSync(join(root, 'packages/contract/test/schema-version-guard.test.ts')))
})

void test('AC-105: the Docker proofs run in their own CI job mapped in the checks stage, and awssandbox runs in no automatic workflow, script or check, only in the manual-only sandbox workflow', () => {
  const pkg = JSON.parse(read('package.json')) as { scripts: Record<string, string> }
  assert.equal(pkg.scripts['test:dockerproofs'], 'node scripts/dockerproofs.mjs')
  const script = read('scripts/dockerproofs.mjs')
  assert.match(script, /\['test', '-race', '-tags', 'dockerproofs', '-count=1', /)
  assert.match(script, /\} finally \{\n\s+compose\('down', '-v', '--remove-orphans'\)/)
  const job = workflows()['dockerproofs.yml'] ?? ''
  assert.match(job, /^ {2}dockerproofs:$/m, 'there is no dockerproofs CI job')
  assert.match(job, /(run: |\n\s+)npm run test:dockerproofs\n/)
  assert.match(job, /uses: sigstore\/cosign-installer@/)
  assert.doesNotMatch(job, /docker compose|BAORI_TEST_/, 'the job starts what the script starts')
  assert.ok(
    ranByChecks().includes('npm run test:dockerproofs'),
    'the checks stage does not run the proofs',
  )
  const { 'aws-sandbox-nightly.yml': manual = '', ...automatic } = workflows()
  assert.match(
    manual,
    /^on:\n {2}workflow_dispatch:\n(?: {2}#.*\n)*\n/mu,
    'the sandbox workflow is not manual-only',
  )
  const everywhere = [...Object.values(automatic), ...Object.values(pkg.scripts), ...ranByChecks()]
  for (const text of everywhere) {
    assert.doesNotMatch(
      text,
      /awssandbox/,
      'the awssandbox tag must never run in CI or the checks stage',
    )
  }
})

void test('AC-105: a failing Docker proof is named again after the services are taken down, past a log cut to its tail', () => {
  const script = read('scripts/dockerproofs.mjs')
  const down = script.indexOf("compose('down', '-v', '--remove-orphans')\n  }")
  const named = script.indexOf('What failed:')
  assert.ok(down > 0 && named > down, 'the failing lines are not printed after the teardown')
  assert.match(script, /--- FAIL\|FAIL\\s\|panic:/u)
  const runner = read('test/go-proofs/runner.ts')
  assert.match(runner, /and go test said:/u, 'a failing Go proof does not carry what go test said')
})

void test('AC-105: the real-AWS sandbox tests build only under awssandbox, and A4 and A8 are measured there', () => {
  const folder = 'runtime/internal/drivers/aws/sandbox'
  for (const name of readdirSync(join(root, folder)).filter((file) => file.endsWith('_test.go'))) {
    const text = read(join(folder, name))
    if (/configured\(t\b/.test(text)) {
      assert.match(
        text,
        /^\/\/go:build awssandbox\b/,
        `${name} reaches real AWS without awssandbox`,
      )
    }
  }
  const open = read(join(folder, 'open_test.go'))
  assert.match(open, /^\/\/go:build awssandbox && awssandboxopen$/m)
  for (const [item, file, name] of [
    ['A4', 'websocket_test.go', 'TestSandboxWebSocketLimits'],
    ['A8', 'streaming_test.go', 'TestSandboxStreamingCeiling'],
  ] as const) {
    const measured = read(join(folder, file))
    assert.match(
      measured,
      /^\/\/go:build awssandbox$/m,
      `${item} does not build under awssandbox alone`,
    )
    assert.match(
      measured,
      new RegExp(`func ${name}\\(t \\*testing\\.T\\)`),
      `${item} has no ${name}`,
    )
    assert.doesNotMatch(open, new RegExp(name), `${item} is still in open_test.go`)
    assert.match(
      read('docs/drivers/aws.md'),
      new RegExp(`\\| ${item} +\\|`),
      `${item} is not listed in aws.md`,
    )
  }
})

const goFiles = (folder: string): string[] =>
  readdirSync(join(root, folder), { recursive: true, encoding: 'utf8' })
    .filter((name) => name.endsWith('.go'))
    .map((name) => join(folder, name))

const OPTIONAL = new Set(['BAORI_TEST_SKIP_BUILD'])
const POOL = new Set(['BAORI_STORE_MAX_OPEN_CONNS'])

/** Each variable a dockerproofs file reads through os.Getenv, by its name or by a constant of its package. */
const proofReads = (): Set<string> => {
  const files = goFiles('runtime')
  const tagged = files.filter((file) => read(file).startsWith('//go:build dockerproofs\n'))
  const read_ = new Set<string>()
  for (const file of tagged) {
    const folder = join(file, '..')
    const consts = new Map(
      files
        .filter((other) => join(other, '..') === folder)
        .flatMap((other) => [
          ...read(other).matchAll(/^\s*(?:const\s+)?(\w+)\s*=\s*"(BAORI_[A-Z0-9_]+)"/gmu),
        ])
        .map((match): [string, string] => [match[1] ?? '', match[2] ?? '']),
    )
    for (const [, argument] of read(file).matchAll(/os\.(?:Getenv|LookupEnv)\(([^)]+)\)/gu)) {
      const name = /^"(BAORI_[A-Z0-9_]+)"$/u.exec(argument ?? '')?.[1] ?? consts.get(argument ?? '')
      if (name !== undefined && !OPTIONAL.has(name)) read_.add(name)
    }
  }
  return read_
}

void test('AC-105: npm run test:dockerproofs exports every variable the Docker proofs read, and only those', async () => {
  const { spawnSync } = await import('node:child_process')
  const printed = spawnSync(process.execPath, ['scripts/dockerproofs.mjs', '--print-env'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(printed.status, 0, printed.stderr)
  const exported = new Set(JSON.parse(printed.stdout) as string[])
  const reads = proofReads()
  assert.ok(reads.size >= 8, `only ${String(reads.size)} variables found`)
  for (const name of reads) assert.ok(exported.has(name), `the script does not export ${name}`)
  for (const name of exported)
    assert.ok(reads.has(name) || POOL.has(name), `the script exports ${name}, which no proof reads`)
})

/** @obligation AC-69 */
void test('AC-69: contracts and signing packages are covered', () => {
  assertSigningCovered(root)
})
