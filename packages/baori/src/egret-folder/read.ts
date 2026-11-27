/**
 * The one reader of the .egret folder (EF-20). A missing folder or file is absent, never a throw, so no command
 * fails when the folder disappears mid-session. Only files git tracks decide that a project is linked; a
 * git-ignored file such as .egret/cache.json is never state.
 */
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

export const egretFolder = '.egret'

/** The committed file that links a project to Egret. */
export const linkFile = '.egret/link.json'

/** The text of a file under .egret, or undefined when the folder or file is missing or unreadable. */
export function readEgretFile(root: string, name: string): string | undefined {
  try {
    return readFileSync(join(root, egretFolder, name), 'utf8')
  } catch {
    return undefined
  }
}

/** Whether git tracks the path. Any git failure means it does not. */
export function isTracked(root: string, path: string): boolean {
  try {
    const ran = spawnSync('git', ['-C', root, 'ls-files', '--error-unmatch', '--', path], {
      encoding: 'utf8',
    })
    return ran.status === 0
  } catch {
    return false
  }
}

/** The parsed link file when git tracks it and it reads as a JSON object, else undefined. */
export function egretLink(root: string): Readonly<Record<string, unknown>> | undefined {
  if (!isTracked(root, linkFile)) return undefined
  const text = readEgretFile(root, 'link.json')
  if (text === undefined) return undefined
  try {
    const value: unknown = JSON.parse(text)
    return typeof value === 'object' && value !== null && !Array.isArray(value)
      ? (value as Record<string, unknown>)
      : undefined
  } catch {
    return undefined
  }
}

/** Whether the project is linked to Egret: decided only by the committed link file. */
export const egretLinked = (root: string): boolean => egretLink(root) !== undefined
