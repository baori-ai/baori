// The checked inputs of node scripts/aws-sandbox.mjs: every value is matched against a strict pattern before any plan
// is made, and the key folder and the env file must sit outside the repository.
import { statSync } from 'node:fs'
import { homedir } from 'node:os'
import { isAbsolute, join, relative, resolve } from 'node:path'
import { parseArgs } from 'node:util'

const COMMANDS = ['setup', 'teardown', 'sweep', 'env']
const HOUR_MS = 3_600_000
const UNIT_MS = { s: 1000, m: 60_000, h: HOUR_MS, d: 24 * HOUR_MS }
// The retention periods CloudWatch Logs accepts.
const RETENTION_DAYS = [1, 3, 5, 7, 14, 30, 60, 90, 120, 150, 180, 365]

const PATTERNS = {
  account: /^[0-9]{12}$/u,
  region: /^[a-z]{2}(-[a-z]+)+-[0-9]$/u,
  'github-repo': /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})\/(?!\.\.?$)[A-Za-z0-9._-]{1,100}$/u,
  'alert-email': /^[A-Za-z0-9._%+-]{1,64}@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}$/u,
  'engine-version': /^[0-9]{2}(\.[0-9]{1,2})?$/u,
  'image-tag': /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/u,
  'min-age': /^[0-9]{1,6}[smhd]?$/u,
  'log-retention-days': /^[0-9]{1,3}$/u,
}

const OPTIONS = {
  account: { type: 'string' },
  region: { type: 'string', default: 'eu-west-3' },
  'github-repo': { type: 'string' },
  'alert-email': { type: 'string' },
  'engine-version': { type: 'string', default: '17.4' },
  'image-tag': { type: 'string', default: 'sandbox' },
  'key-dir': { type: 'string' },
  'env-file': { type: 'string' },
  'ca-file': { type: 'string' },
  'min-age': { type: 'string', default: '1h' },
  'log-retention-days': { type: 'string', default: '3' },
  'dry-run': { type: 'boolean', default: false },
  yes: { type: 'boolean', default: false },
}

const fail = (message) => {
  throw new Error(message)
}

const checked = (values) => {
  for (const [name, pattern] of Object.entries(PATTERNS)) {
    const value = values[name]
    if (value !== undefined && !pattern.test(value))
      fail(`--${name} ${JSON.stringify(value)} is refused`)
  }
}

const outside = (root, name, path) => {
  const full = resolve(path)
  const inside = relative(root, full)
  if (!isAbsolute(inside) && !inside.startsWith('..')) {
    fail(`--${name} ${full} is inside the repository; keep it outside`)
  }
  return full
}

/**
 * The extra CA a TLS-inspecting proxy needs, as a PEM file the image build trusts in its build stages alone; a path
 * that is not a file is refused before anything is built.
 */
const caFileOf = (path) => {
  if (path === undefined) return undefined
  const full = resolve(path)
  const file = statSync(full, { throwIfNoEntry: false })?.isFile() === true
  if (!file) fail(`--ca-file ${full} is not a file; give the PEM file of the proxy's CA`)
  return full
}

const ageMs = (text) => {
  const unit = /[smhd]$/u.test(text) ? text.at(-1) : 's'
  return Number.parseInt(text, 10) * UNIT_MS[unit]
}

const required = (command, values) => {
  if (command !== 'env' && values.account === undefined) fail(`${command} needs --account`)
  if (command === 'setup' && values['alert-email'] === undefined) fail('setup needs --alert-email')
  if (values['github-repo'] === '') fail('--github-repo is empty')
  const days = Number(values['log-retention-days'])
  if (!RETENTION_DAYS.includes(days))
    fail(`--log-retention-days ${String(days)} is not a CloudWatch period`)
}

/** Reads the command line, refusing anything that does not match its pattern, and gives the inputs. */
export const inputsOf = (args, root, home = homedir()) => {
  const { values, positionals } = parseArgs({ args, options: OPTIONS, allowPositionals: true })
  const [command] = positionals
  if (positionals.length !== 1 || !COMMANDS.includes(command)) {
    fail(`usage: node scripts/aws-sandbox.mjs <${COMMANDS.join('|')}> [options]`)
  }
  checked(values)
  required(command, values)
  const folder = join(home, '.baori-sandbox')
  return {
    command,
    account: values.account,
    region: values.region,
    githubRepo: values['github-repo'],
    alertEmail: values['alert-email'],
    engineVersion: values['engine-version'],
    imageTag: values['image-tag'],
    keyDir: outside(root, 'key-dir', values['key-dir'] ?? join(folder, 'keys')),
    envFile: outside(root, 'env-file', values['env-file'] ?? join(folder, 'env')),
    caFile: caFileOf(values['ca-file']),
    minAgeMs: ageMs(values['min-age']),
    retentionDays: Number(values['log-retention-days']),
    dryRun: values['dry-run'],
    yes: values.yes,
    root,
  }
}
