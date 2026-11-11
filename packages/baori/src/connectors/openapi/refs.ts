import { existsSync, realpathSync } from 'node:fs'
import { dirname, resolve, sep } from 'node:path'

import { refLoop, refMissing, refOutside, refRemote } from '../../errors/connectors/openapi.js'

/** What following a reference needs: whose description it is, the project and how a file is read. */
export interface RefContext {
  readonly connection: string
  readonly root: string
  readonly load: (path: string) => unknown
}

const REMOTE = /^(?:[a-z][a-z0-9+.-]*:|\/\/)/iu

type Json = Readonly<Record<string, unknown>>

const isObject = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** Whether a path is the folder or lies inside it. */
export function inside(folder: string, path: string): boolean {
  return path === folder || path.startsWith(`${folder}${sep}`)
}

/** A file of the project by its real place on disk, or nothing when it is missing or outside. */
export function projectFile(root: string, path: string): string | undefined {
  const project = realpathSync(root)
  if (!inside(resolve(root), path) && !inside(project, path)) return undefined
  if (!existsSync(path)) return undefined
  const real = realpathSync(path)
  return inside(project, real) ? real : undefined
}

/** Where a value sits: the file it was read from and the references followed to reach it. */
export interface Place {
  readonly file: string
  readonly trail: readonly string[]
}

function fileOf(context: RefContext, ref: string, from: string): string {
  const [named = ''] = ref.split('#')
  if (named === '') return from
  const path = resolve(dirname(from), decodeURIComponent(named))
  const project = realpathSync(context.root)
  if (!inside(resolve(context.root), path) && !inside(project, path)) {
    throw refOutside(context.connection, ref)
  }
  const real = projectFile(context.root, path)
  if (real !== undefined) return real
  throw existsSync(path) ? refOutside(context.connection, ref) : refMissing(context.connection, ref)
}

const unescaped = (part: string): string =>
  decodeURIComponent(part).replaceAll('~1', '/').replaceAll('~0', '~')

function at(document: unknown, pointer: string): unknown {
  let found = document
  for (const part of pointer.split('/').slice(1)) {
    if (Array.isArray(found)) found = (found as unknown[])[Number(part)]
    else if (isObject(found)) found = found[unescaped(part)]
    else return undefined
  }
  return found
}

function followed(context: RefContext, ref: string, from: Place): [unknown, Place] {
  if (REMOTE.test(ref)) throw refRemote(context.connection, ref)
  const [, pointer = ''] = ref.split('#')
  const file = fileOf(context, ref, from.file)
  const key = `${file}#${pointer}`
  if (from.trail.includes(key)) throw refLoop(context.connection, ref)
  const found = at(context.load(file), pointer)
  if (found === undefined) throw refMissing(context.connection, ref)
  return [found, { file, trail: [...from.trail, key] }]
}

/**
 * A copy of a value with every reference in it replaced by what it points at, in this file or in
 * another file of the project. A reference to a web address, to a place outside the project or
 * back to itself stops with a sentence. Nothing is fetched.
 */
export function inlined(context: RefContext, value: unknown, from: Place): unknown {
  if (Array.isArray(value)) return value.map((one) => inlined(context, one, from))
  if (!isObject(value)) return value
  if (typeof value.$ref === 'string')
    return inlined(context, ...followed(context, value.$ref, from))
  const fields = Object.entries(value).map(([key, field]) => [key, inlined(context, field, from)])
  return Object.fromEntries(fields) as unknown
}
