import { Buffer } from 'node:buffer'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), '../..')
const VERSION = /^v?(\d+\.\d+\.\d+)$/u
const BOT = {
  name: 'github-actions[bot]',
  email: '41898282+github-actions[bot]@users.noreply.github.com',
}

/** A refusal that says what to do next. The command prints it and ends red. */
export class PublishRefusal extends Error {}

/** The repositories a release writes to, by what each holds. This file is the only place that names them. */
export const repositories = () =>
  JSON.parse(readFileSync(join(ROOT, 'plugins/repositories.json'), 'utf8'))

export const remoteOf = (repository) => `https://github.com/${repository}.git`

/** The version of a finished release, with or without its v. */
export function releasedVersion(given) {
  const version = VERSION.exec(given ?? '')?.[1]
  if (version === undefined)
    throw new PublishRefusal(
      `"${given ?? ''}" is no released version. Give one such as v0.1.2, the tag of the release.`,
    )
  return version
}

const parts = (version) => version.split('.').map(Number)

/** Whether one released version is newer than another. */
export function newer(one, other) {
  const [a, b] = [parts(one), parts(other)]
  const at = a.findIndex((part, index) => part !== b[index])
  return at !== -1 && a[at] > b[at]
}

/** Refuses to take what is published back to an older version. */
export function refuseOlder(there, version, what) {
  if (/^\d+\.\d+\.\d+$/u.test(there ?? '') && newer(there, version))
    throw new PublishRefusal(`${what} is at v${there}, which is newer than v${version}.`)
}

/** The token of a repository, or a refusal that names the secret. A dry run needs none. */
export function tokenOf(secret, { dryRun, env = process.env }) {
  if (dryRun) return undefined
  const token = env[secret] ?? ''
  if (token === '')
    throw new PublishRefusal(
      `${secret} is not set. Add it as a secret of this job's environment, then run the job again.`,
    )
  return token
}

/**
 * The environment git runs in: its own settings and no prompt. The token goes in as a header for github.com alone, so
 * it is in no address, no argument and no file of the clone.
 */
export function gitEnvironment(token, env = process.env) {
  const settings = [
    ['user.name', BOT.name],
    ['user.email', BOT.email],
    ['core.autocrlf', 'false'],
    ['init.defaultBranch', 'main'],
  ]
  if (token !== undefined) {
    const basic = Buffer.from(`x-access-token:${token}`).toString('base64')
    settings.push(['http.https://github.com/.extraheader', `AUTHORIZATION: basic ${basic}`])
  }
  const named = settings.flatMap(([key, value], at) => [
    [`GIT_CONFIG_KEY_${at}`, key],
    [`GIT_CONFIG_VALUE_${at}`, value],
  ])
  return {
    PATH: env.PATH,
    HOME: env.HOME,
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_TERMINAL_PROMPT: '0',
    GIT_CONFIG_COUNT: String(settings.length),
    ...Object.fromEntries(named),
  }
}

/** Runs git and gives its output, or fails with what git said. */
export function git(args, { cwd, env }) {
  const ran = spawnSync('git', args, { cwd, env, encoding: 'utf8', maxBuffer: 2 ** 26 })
  if (ran.error !== undefined) throw ran.error
  if (ran.status !== 0) throw new Error(`git ${args[0]} failed: ${ran.stderr.trim()}`)
  return ran.stdout.trim()
}

/** Clones a repository into a folder of its own for as long as use runs. An empty repository is a fine one. */
export function withClone(remote, env, use) {
  const folder = mkdtempSync(join(tmpdir(), 'baori-publish-'))
  try {
    git(['clone', '--quiet', remote, folder], { env })
    return use(folder, (...args) => git(args, { cwd: folder, env }))
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

/** Runs a command line: its one line on success, its refusal as an error GitHub shows otherwise. */
export function runCommand(command) {
  try {
    process.stdout.write(`${command(process.argv.slice(2))}\n`)
  } catch (error) {
    process.stderr.write(`::error::${error instanceof Error ? error.message : String(error)}\n`)
    process.exitCode = 1
  }
}
