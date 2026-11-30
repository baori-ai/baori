import { execFileSync, spawn } from 'node:child_process'
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const five = [
  'acme-shop',
  'ask-the-handbook',
  'lead-follow-up',
  'meeting-follow-up',
  'support-triage',
]
/** The packed baori with its five examples: pinned with margin over what a pack measured at the time. */
const packLimitBytes = 3 * 1024 * 1024
const limitMs = 60_000
const devKey = 'Bearer DEV_KEY'
const liveKey =
  /sk-ant-[A-Za-z0-9_-]{10,}|sk-[A-Za-z0-9]{32,}|xox[abp]-[A-Za-z0-9-]{10,}|ghp_[A-Za-z0-9]{20,}/u

const work = mkdtempSync(join(tmpdir(), 'baori-pack-'))
const unpacked = join(work, 'unpacked')
const project = join(work, 'project')
const tarballs: string[] = []
let baoriTarball = ''

/** Workspace packages a created project needs: baori and, through the examples, their connectors and models. */
function closure(roots: readonly string[]): string[] {
  const folders = new Map<string, string>()
  for (const folder of readdirSync(join(repo, 'packages'))) {
    const file = join(repo, 'packages', folder, 'package.json')
    if (existsSync(file))
      folders.set((JSON.parse(readFileSync(file, 'utf8')) as { name: string }).name, folder)
  }
  const seen = new Set<string>()
  const visit = (name: string): void => {
    const folder = folders.get(name)
    if (folder === undefined || seen.has(name)) return
    seen.add(name)
    const pkg = JSON.parse(
      readFileSync(join(repo, 'packages', folder, 'package.json'), 'utf8'),
    ) as {
      dependencies?: Record<string, string>
    }
    for (const dependency of Object.keys(pkg.dependencies ?? {})) visit(dependency)
  }
  roots.forEach(visit)
  return [...seen].map((name) => folders.get(name) ?? '')
}

/**
 * The tarball npm packs for one workspace. A prepack script prints before the JSON, and npm gives an array, or an
 * object by name with --workspace.
 */
function packOf(folder: string): string {
  const out = execFileSync(
    'npm',
    ['pack', '--json', '--pack-destination', work, '--workspace', `packages/${folder}`],
    {
      cwd: repo,
      encoding: 'utf8',
      env: { ...process.env, NODE_OPTIONS: '' },
    },
  )
  const json = out.slice(out.search(/^[[{]/mu))
  const parsed = JSON.parse(json) as { filename: string }[] | Record<string, { filename: string }>
  const [packed] = Array.isArray(parsed) ? parsed : Object.values(parsed)
  return join(work, packed?.filename ?? '')
}

/** Every dependency the five examples name, in either kind, by name with its range. */
function exampleDependencies(): Map<string, string> {
  const found = new Map<string, string>()
  for (const name of five) {
    const file = join(repo, 'examples', name, 'agents', 'package.json')
    if (!existsSync(file)) continue
    const pkg = JSON.parse(readFileSync(file, 'utf8')) as Record<
      string,
      Record<string, string> | undefined
    >
    for (const [name, range] of Object.entries({ ...pkg.dependencies, ...pkg.devDependencies }))
      found.set(name, range)
  }
  return found
}

/** The registry packages the examples name, such as zod, installed beside the tarballs as a person's install does. */
const registryDependencies = (): string[] =>
  [...exampleDependencies()]
    .filter(([name]) => name !== 'baori' && !name.startsWith('@baori/'))
    .map(([name, range]) => `${name}@${range}`)

before(() => {
  mkdirSync(unpacked)
  const named = [...exampleDependencies().keys()].filter((name) => name.startsWith('@baori/'))
  const dependencies = new Set<string>(['baori', ...named])
  for (const folder of closure([...dependencies])) {
    const tarball = packOf(folder)
    tarballs.push(tarball)
    if (folder === 'baori') baoriTarball = tarball
  }
  execFileSync('tar', ['-xzf', baoriTarball, '-C', unpacked])
})

after(() => {
  rmSync(work, { recursive: true, force: true })
})

function allFiles(folder: string): string[] {
  return readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name).slice(unpacked.length + 1))
}

// @obligation AC-33
void test('the packed package ships the five examples and nothing else', () => {
  const files = allFiles(join(unpacked, 'package', 'examples'))
  const shipped = new Set(files.map((file) => file.split('/')[2]))
  assert.deepEqual([...shipped].sort(), five)
  for (const name of five)
    assert.ok(files.includes(`package/examples/${name}/agents/baori.config.ts`), name)
  const unwanted =
    /(?:^|\/)(?:node_modules|\.baori|tests?|storage)\/|\.test\.ts$|(?:^|\/)\.env(?:\.(?!example$).*)?$/u
  assert.deepEqual(
    files.filter((file) => unwanted.test(file)),
    [],
  )
  for (const file of files)
    assert.doesNotMatch(readFileSync(join(unpacked, file), 'utf8'), liveKey, file)
  const size = execFileSync('stat', ['-f', '%z', baoriTarball], { encoding: 'utf8' })
  assert.ok(Number(size) < packLimitBytes, `the pack is ${size.trim()} bytes`)
})

/** The environment of a person with no key: nothing of Baori's or any model's. */
const bare = (): NodeJS.ProcessEnv =>
  Object.fromEntries(
    Object.entries(process.env).filter(
      ([key]) => !/^(?:BAORI_|ANTHROPIC_|OPENAI_|MISTRAL_|NODE_OPTIONS$)/u.test(key),
    ),
  )

const cli = (): string => join(project, 'node_modules', 'baori', 'bin', 'baori.js')

/**
 * A clean project with the tarballs installed, no workspace links, and the guard's source where dev finds it. Dev
 * builds the guard from that copy; a cold Go build cache would put minutes of compiling inside the clock, so the build
 * is warmed here, with the install, as test/living-view-acceptance.test.ts does.
 */
function install(): void {
  mkdirSync(project)
  writeFileSync(
    join(project, 'package.json'),
    JSON.stringify({ name: 'clean', private: true, type: 'module' }),
  )
  execFileSync(
    'npm',
    ['install', '--no-audit', '--no-fund', ...tarballs, ...registryDependencies()],
    {
      cwd: project,
      env: bare(),
      stdio: 'pipe',
    },
  )
  cpSync(join(repo, 'runtime'), join(project, 'runtime'), {
    recursive: true,
    filter: (path) => !/(?:\/bin|coverage\.out|\.log)$/u.test(path),
  })
  execFileSync('go', ['build', '-o', '/dev/null', './cmd/guard'], { cwd: join(project, 'runtime') })
}

/** What dev has printed, a promise of it serving, and how to stop it. */
interface Dev {
  readonly text: () => string
  readonly serving: Promise<void>
  readonly stop: () => void
}

/** The last line of the banner, which dev prints once the guard and the worker serve. */
const bannerEnd = '/api/approvals/<approvalId>'

/**
 * Dev of an app on fakes in its own process group. It serves once the banner ends; it fails as soon as dev ends
 * first, or when a minute passes on the real clock, with what dev printed. The minute is the real deadline AC-34
 * measures, so it is an AbortSignal.timeout, never a faked clock. Stopping a dev that already ended does nothing, since it has
 * no process group left.
 */
function startDev(app: string): Dev {
  const child = spawn(process.execPath, [cli(), 'dev'], {
    cwd: app,
    env: bare(),
    detached: true,
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  let text = ''
  const serving = new Promise<void>((resolve, reject) => {
    const failed = (why: string): void => {
      reject(new Error(`dev ${why}:\n${text}`))
    }
    const deadline = AbortSignal.timeout(limitMs)
    const late = (): void => {
      failed('did not serve within a minute')
    }
    deadline.addEventListener('abort', late, { once: true })
    const heard = (chunk: Buffer): void => {
      text += chunk.toString()
      if (!text.includes(bannerEnd)) return
      deadline.removeEventListener('abort', late)
      resolve()
    }
    child.stdout.on('data', heard)
    child.stderr.on('data', heard)
    child.on('exit', () => {
      deadline.removeEventListener('abort', late)
      failed('ended before it served')
    })
  })
  return {
    text: () => text,
    serving,
    stop: () => {
      if (child.exitCode === null && child.signalCode === null)
        process.kill(-(child.pid ?? 0), 'SIGKILL')
    },
  }
}

/** The input an example's README tells a person to try, in one line, as the person puts it in place of <input>. */
function readmeInput(app: string): string {
  const readme = readFileSync(join(app, '..', 'README.md'), 'utf8')
  const block = /try this input[^`]*```json\n([\s\S]*?)```/iu.exec(readme)?.[1]
  assert.ok(block !== undefined, 'the README gives an input to try')
  return JSON.stringify(JSON.parse(block))
}

/**
 * Runs the start command dev printed and gives the events address of the run it started. An agent with no
 * samples.json prints <input>, which is given the input its README says to try.
 */
function startRun(banner: string, app: string): string {
  const lines = banner.split('\n')
  const at = lines.findIndex((line) => line.startsWith('Start a run on fakes'))
  const command = (lines[at + 1] ?? '').trim()
  const given = command.includes('<input>')
    ? command.replace('<input>', readmeInput(app).replaceAll("'", "'\\''"))
    : command
  const answer = execFileSync('sh', ['-c', given], { encoding: 'utf8' })
  const { runId } = JSON.parse(answer) as { runId?: string }
  assert.ok(runId !== undefined, `the start command gave no run: ${answer}`)
  return `${/Run API: (\S+)/u.exec(banner)?.[1] ?? ''}/${runId}/events`
}

/** Reads a run's events until it finishes or asks for an approval; an error event fails it. */
async function played(url: string): Promise<void> {
  const response = await fetch(url, {
    headers: { authorization: devKey },
    signal: AbortSignal.timeout(limitMs),
  })
  const reader = response.body?.pipeThrough(new TextDecoderStream()).getReader()
  let seen = ''
  for (;;) {
    const part = await reader?.read()
    assert.ok(part !== undefined && !part.done, `the run neither finished nor asked: ${seen}`)
    seen += part.value
    assert.ok(!seen.includes('"RUN_ERROR"'), seen)
    if (seen.includes('"RUN_FINISHED"') || seen.includes('approval.requested')) return
  }
}

async function play(app: string): Promise<void> {
  const dev = startDev(app)
  try {
    await dev.serving
    await played(startRun(dev.text(), app))
  } finally {
    dev.stop()
  }
}

// @obligation AC-34
void test('each example goes from create to a playing run under a minute with no key', async () => {
  install()
  for (const name of five) {
    const started = performance.now()
    execFileSync(process.execPath, [cli(), 'create', name, '--example', name], {
      cwd: project,
      env: bare(),
    })
    await play(join(project, name, 'agents'))
    const took = performance.now() - started
    assert.ok(took < limitMs, `${name} took ${String(Math.round(took))} ms`)
  }
})
