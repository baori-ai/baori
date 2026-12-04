import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

export const packageRoot = fileURLToPath(new URL('..', import.meta.url))
export const BUDGET_BYTES = 300_000
const BUILD_SENTENCE = 'Run npm run build first'

const filesUnder = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))

const newest = (files: string[]): number => Math.max(...files.map((file) => statSync(file).mtimeMs))

export const requireFreshBundle = (root = packageRoot): string => {
  const assets = join(root, 'static', 'assets')
  if (!existsSync(join(root, 'static', 'index.html')) || !existsSync(assets)) {
    throw new Error(`${BUILD_SENTENCE}: the view bundle is missing`)
  }
  const built = filesUnder(assets).filter((file) => /\.(js|css)$/.test(file))
  if (built.length === 0) throw new Error(`${BUILD_SENTENCE}: the view bundle holds no code`)
  if (newest(built) < newest(filesUnder(join(root, 'src')))) {
    throw new Error(`${BUILD_SENTENCE}: the view bundle is older than src`)
  }
  return assets
}

export const gzippedSize = (assets: string): number =>
  filesUnder(assets)
    .filter((file) => /\.(js|css)$/.test(file))
    .reduce((total, file) => total + gzipSync(readFileSync(file)).length, 0)

export const withinBudget = (bytes: number): boolean => bytes > 0 && bytes < BUDGET_BYTES

/** How long a wait on a run of the real dev may take: each worker step forks a sealed child, CPU work a busy
 * CI runner shares with parallel files and browsers, so a run takes far longer there than on a quiet machine. */
export const UNDER_LOAD_MS = 90_000
