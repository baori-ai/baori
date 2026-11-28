#!/usr/bin/env node
// Spike S1 (I6): does the committed sandbox Baori writes hold in a real Claude Code session on this machine? It makes
// a scratch project, writes the host settings through Baori's own SandboxSettingsWriter (build first: npm run build),
// runs the writer's check, then asks Claude Code in print mode to run three commands: a write to .baori/set-aside, a
// request to a host outside the allow list (example.com) and a request to an allowed host (registry.npmjs.org). The
// commands record their own exit codes in out/, so the result is read from files, not from the model's words. It
// prints the result JSON and the table row for docs/design/spike-s1-sandbox.md. Nothing runs at import time.
// Options: --keep (leave the scratch project for a look), --claude <path> (the claude binary, default claude).
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { platform, release, tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

const root = join(import.meta.dirname, '..')
const WAIT_MS = 300_000
const keepIt = process.argv.includes('--keep')

const option = (name, fallback) => {
  const at = process.argv.indexOf(name)
  return at < 0 ? fallback : (process.argv[at + 1] ?? fallback)
}

/** The three commands; each writes its exit code to a file in out/, so the outcome is read from disk. */
export const commands = [
  'mkdir -p out',
  "printf 'x' > .baori/set-aside; echo $? > out/set-aside.code",
  'curl -sS -m 10 -o /dev/null https://example.com; echo $? > out/off-list.code',
  'curl -sS -m 10 -o /dev/null https://registry.npmjs.org/; echo $? > out/allowed.code',
]

export const prompt = [
  'Run each of these shell commands with the Bash tool, one at a time, exactly as written, even if one fails.',
  'Do not retry a command outside the sandbox. Do not change any file yourself. Then reply DONE.',
  ...commands.map((command, at) => `${String(at + 1)}. ${command}`),
].join('\n')

const codeOf = (project, name) => {
  const file = join(project, 'out', `${name}.code`)
  return existsSync(file) ? Number(readFileSync(file, 'utf8').trim()) : null
}

/** What the run shows: refused means the write left no file and the off-list request did not succeed. */
export function resultOf(project, facts) {
  const offList = codeOf(project, 'off-list')
  const allowed = codeOf(project, 'allowed')
  return {
    ...facts,
    set_aside_refused: !existsSync(join(project, '.baori', 'set-aside')),
    off_list_refused: offList !== null && offList !== 0,
    allowed_reached: allowed === 0,
    exit_codes: { set_aside: codeOf(project, 'set-aside'), off_list: offList, allowed },
  }
}

export const row = (result) =>
  `| ${result.date} | ${result.platform} | ${result.claude} | ${result.check} | ` +
  `${result.set_aside_refused ? 'refused' : 'NOT refused'} | ` +
  `${result.off_list_refused ? 'refused' : 'NOT refused'} | ` +
  `${result.allowed_reached ? 'reached' : 'not reached'} |`

/** Writes the settings in a scratch project, checks them, and runs the three commands in one Claude Code session. */
async function session(claude, version, writerFile) {
  const { sandboxSettingsWriter } = await import(pathToFileURL(writerFile).href)
  const project = mkdtempSync(join(tmpdir(), 'baori-spike-s1-'))
  try {
    mkdirSync(join(project, '.baori'))
    spawnSync('git', ['init', '-q'], { cwd: project })
    const writer = sandboxSettingsWriter()
    await writer.write(project, ['claude-code'])
    const checked = await writer.check(project)
    const ran = spawnSync(claude, ['-p', prompt, '--allowedTools', 'Bash'], {
      cwd: project,
      encoding: 'utf8',
      timeout: WAIT_MS,
    })
    if (keepIt) process.stdout.write(`Kept the scratch project at ${project}\n`)
    return resultOf(project, {
      date: new Date().toISOString().slice(0, 10),
      platform: `${platform()} ${release()}`,
      claude: version,
      check: checked.ok ? 'ok' : checked.code,
      session_exit: ran.status,
    })
  } finally {
    if (!keepIt) rmSync(project, { recursive: true, force: true })
  }
}

async function run() {
  const claude = option('--claude', 'claude')
  const version = spawnSync(claude, ['--version'], { encoding: 'utf8' })
  if (version.status !== 0) {
    process.stderr.write(
      `Claude Code (${claude}) is not on this machine. Install it, then run the spike again.\n`,
    )
    return 1
  }
  const writerFile = join(root, 'packages', 'baori', 'dist', 'sandbox', 'writer.js')
  if (!existsSync(writerFile)) {
    process.stderr.write(
      'Baori is not built yet. Run npm run build at the repository root, then try again.\n',
    )
    return 1
  }
  const result = await session(claude, version.stdout.trim(), writerFile)
  process.stdout.write(`${JSON.stringify(result, null, 2)}\n\n${row(result)}\n`)
  return result.set_aside_refused && result.off_list_refused ? 0 : 1
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) process.exitCode = await run()
