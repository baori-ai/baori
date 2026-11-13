import { basename } from 'node:path'

import { storeClash } from '../errors/memory/memory.js'
import { kebabCase } from '../names.js'

/** The two kinds of store a class file under app/ can give. */
export type StoreKind = 'memory' | 'knowledge'

/** Where a memory or knowledge class lives, and the one agent that owns it when it is an agent's own. */
export interface StoreHome {
  readonly file: string
  readonly agent: string | undefined
}

const NOT_A_CLASS_FILE = /\.(test|spec|d)\.ts$/

function homeOf(
  parts: readonly string[],
): { kind: StoreKind; agent: string | undefined } | undefined {
  const kind = parts.at(-2)
  if (kind !== 'memory' && kind !== 'knowledge') return undefined
  const folders = parts.slice(1, -2)
  const at = folders.indexOf('agents')
  const layered = folders.length <= 1 || (at >= 0 && at === folders.length - 2)
  if (!layered) return undefined
  return { kind, agent: at >= 0 ? folders[at + 1] : undefined }
}

/**
 * The memory and knowledge class files of app/, by kind and name: app/memory/ for the business,
 * app/<module>/memory/ for a module, an agent's folder for that agent. Two files giving one name
 * are refused, whatever their layers.
 */
export function storeFilesOf(files: readonly string[]): ReadonlyMap<string, StoreHome> {
  const homes = new Map<string, StoreHome>()
  for (const file of files) {
    if (!file.endsWith('.ts') || NOT_A_CLASS_FILE.test(file)) continue
    const home = homeOf(file.split('/'))
    if (home === undefined) continue
    const id = `${home.kind}:${kebabCase(basename(file, '.ts'))}`
    const known = homes.get(id)
    if (known !== undefined) throw storeClash(id, [known.file, file])
    homes.set(id, { file, agent: home.agent })
  }
  return homes
}
