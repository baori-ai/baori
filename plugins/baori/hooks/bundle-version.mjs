// SessionStart: keeps a project's bundle.yaml managed_version equal to the Paqad version this plugin bundles,
// then hands the session start to Paqad's own script with the same arguments and the same stdin.
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { Buffer } from 'node:buffer'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const BUNDLE = join('.paqad', 'configs', 'bundle.yaml')
const PLUGIN_ID = 'baori@eliyce'
const SEMVER = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$/u

/** The value of a top-level `key: value` line, without quotes or a trailing comment. */
function topLevel(text, key) {
  const match = new RegExp(`^${key}:[ \\t]*(.*)$`, 'mu').exec(text)
  if (match === null) return undefined
  return match[1]
    .replace(/[ \t]+#.*$/u, '')
    .trim()
    .replace(/^(['"])(.*)\1$/u, '$2')
}

/**
 * Sets managed_version in <root>/.paqad/configs/bundle.yaml to `version` when the file is Baori's and holds
 * another version, higher or lower. Writes only that line, through a temp file in the same folder and a rename, so
 * a reader never sees half a file. Returns true when it wrote.
 */
export function syncManagedVersion(root, version) {
  if (!SEMVER.test(version)) return false
  const file = join(root, BUNDLE)
  if (!existsSync(file)) return false
  const text = readFileSync(file, 'utf8')
  if (topLevel(text, 'plugin_id') !== PLUGIN_ID) return false
  const current = topLevel(text, 'managed_version')
  if (current === version) return false
  const line = `managed_version: ${version}`
  const next =
    current === undefined
      ? `${text}${text.endsWith('\n') ? '' : '\n'}${line}\n`
      : text.replace(/^managed_version:.*$/mu, line)
  const temp = join(dirname(file), `.bundle.yaml.${process.pid}.tmp`)
  writeFileSync(temp, next)
  renameSync(temp, file)
  return true
}

function main() {
  const here = dirname(fileURLToPath(import.meta.url))
  const pluginRoot = join(here, '..')
  let stdin
  try {
    stdin = readFileSync(0)
  } catch {
    stdin = Buffer.alloc(0)
  }
  try {
    let cwd = process.cwd()
    try {
      const payload = JSON.parse(stdin.toString('utf8'))
      if (typeof payload?.cwd === 'string' && payload.cwd !== '') cwd = payload.cwd
    } catch {
      cwd = process.cwd()
    }
    const pkg = JSON.parse(readFileSync(join(pluginRoot, 'package.json'), 'utf8'))
    syncManagedVersion(cwd, String(pkg.version))
  } catch (error) {
    const why = error instanceof Error ? error.message : String(error)
    process.stderr.write(
      `Baori could not update .paqad/configs/bundle.yaml (${why}). Paqad still starts; run the session again or edit managed_version by hand.\n`,
    )
  }
  const start = join(pluginRoot, 'runtime', 'hooks', 'plugin-session-start.mjs')
  const result = spawnSync(process.execPath, [start, ...process.argv.slice(2)], {
    input: stdin,
    stdio: ['pipe', 'inherit', 'inherit'],
  })
  if (result.status === null) process.stderr.write(`${notStarted(result)}\n`)
  process.exit(result.status ?? 1)
}

/** The one sentence said when Paqad's session start could not be launched or was killed. */
export function notStarted({ error, signal }) {
  const why = error instanceof Error ? error.message : `it was stopped by ${String(signal)}`
  return `Paqad's session start did not run (${why}), so Baori's checks may be off for this session: reinstall or update the Baori plugin, then start a new session.`
}

function runsDirectly() {
  try {
    return realpathSync(process.argv[1]) === realpathSync(fileURLToPath(import.meta.url))
  } catch {
    return false
  }
}

if (runsDirectly()) main()
