import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { rebuildKept } from '../../../errors/cli.js'
import { buildProject } from '../../build/build-project.js'
import { landingOf, stamp } from '../landed-plans.js'

const folders = ['config', 'entries'] as const
const configFile = 'baori.config.ts'

/** What the guard reads once, when it starts. The plans and the ways in are read again on every swap. */
const readAtStart = [
  'approvers',
  'brain',
  'connections',
  'learning',
  'models',
  'signin',
  'store',
  'tools',
  'usage',
] as const

function filesIn(root: string, folder: string): string[] {
  if (!existsSync(join(root, folder))) return []
  return readdirSync(join(root, folder), { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && !entry.name.startsWith('.'))
    .map((entry) => join(entry.parentPath, entry.name))
}

/** baori.config.ts and every file of config/ and entries/, by name, time and size. A file gone mid-read reads as a change. */
export function sourcesFingerprint(root: string): string {
  const config = join(root, configFile)
  const files = [
    ...(existsSync(config) ? [config] : []),
    ...folders.flatMap((folder) => filesIn(root, folder)),
  ]
  try {
    return files
      .sort()
      .map((file) => stamp(file, file))
      .join('\n')
  } catch {
    return ''
  }
}

const textOf = (file: string): string => (existsSync(file) ? readFileSync(file, 'utf8') : '')

/**
 * The digest of what the guard read when it started, so a build that changed any of it is noticed. A live run counts
 * baori.config.ts too, since that file says whether its tools are live.
 */
export function guardFilesDigest(root: string, live: boolean): string {
  const hash = createHash('sha256')
  for (const name of readAtStart)
    hash.update(`${name}\n${textOf(join(root, '.baori', `${name}.json`))}\n`)
  if (live) hash.update(textOf(join(root, configFile)))
  return hash.digest('hex')
}

/** Builds the project once each time its config settles on a change. The plans it writes then land as any build's do. */
export function sourceBuilds(root: string, baseline: string): () => Promise<void> {
  const changed = landingOf(() => sourcesFingerprint(root), baseline)
  return async () => {
    if (!changed()) return
    try {
      await buildProject(root)
    } catch (error) {
      throw rebuildKept(
        (error instanceof Error ? error.message : String(error)).split('\n')[0] ?? '',
      )
    }
  }
}
