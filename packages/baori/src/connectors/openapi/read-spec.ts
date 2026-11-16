import { readFileSync, statSync } from 'node:fs'
import { extname, isAbsolute, relative, resolve } from 'node:path'

import {
  specMissing,
  specOutside,
  specUnreadable,
  specVersion,
} from '../../errors/connectors/openapi.js'
import { yamlOf } from '../../project/yaml-text.js'
import { inlined, inside, projectFile, type RefContext } from './refs.js'

/** An API description as read from the project: where it is and how its parts are read whole. */
export interface ApiSpec {
  readonly connection: string
  /** The description file, as the project-relative path a person reads. */
  readonly file: string
  readonly document: Readonly<Record<string, unknown>>
  /** A part of the description with every reference in it followed. */
  readonly whole: (value: unknown) => unknown
}

/** The most bytes an API description file may hold before it is parsed (RL-42d5): 4 MiB. */
export const OPENAPI_SPEC_MAX_BYTES: number = 4 * 1024 * 1024

const VERSION = /^3\.[01](?:\.\d+)?(?:-[\w.-]+)?$/u

function parsed(
  text: string,
  path: string,
  refuse: (why: string, cause: unknown) => never,
): unknown {
  if (extname(path) !== '.json') return yamlOf(text, refuse)
  try {
    return JSON.parse(text) as unknown
  } catch (error) {
    return refuse('it is not a valid document', error)
  }
}

function loader(connection: string, root: string): (path: string) => unknown {
  const read = new Map<string, unknown>()
  return (path) => {
    if (!read.has(path)) {
      const shown = relative(root, path)
      if (!['.json', '.yaml', '.yml'].includes(extname(path))) {
        throw specUnreadable(connection, shown, 'its name does not say whether it is JSON or YAML')
      }
      const refuse = (why: string, cause: unknown): never => {
        throw specUnreadable(connection, shown, { why, cause })
      }
      const { size } = statSync(path)
      if (size > OPENAPI_SPEC_MAX_BYTES) {
        throw specUnreadable(
          connection,
          shown,
          `it is ${String(size)} bytes, over the ${String(OPENAPI_SPEC_MAX_BYTES)} byte cap`,
        )
      }
      read.set(path, parsed(readFileSync(path, 'utf8'), path, refuse))
    }
    return read.get(path)
  }
}

function specPath(connection: string, root: string, named: unknown): string {
  if (typeof named !== 'string' || named === '') throw specMissing(connection, String(named))
  const path = resolve(root, named)
  if (isAbsolute(named) || !inside(resolve(root), path)) throw specOutside(connection, named)
  const real = projectFile(root, path)
  if (real === undefined) throw specMissing(connection, named)
  return real
}

/**
 * Reads the API description a connection names: one checked-in file of the project, JSON or YAML,
 * OpenAPI 3.0 or 3.1. A path outside the project, a missing file, a document that does not parse
 * or another version stops with a sentence that names the connection. Nothing is fetched.
 */
export function readSpec(root: string, connection: string, named: unknown): ApiSpec {
  const path = specPath(connection, root, named)
  const file = String(named)
  const load = loader(connection, root)
  const document = load(path)
  if (typeof document !== 'object' || document === null || Array.isArray(document)) {
    throw specUnreadable(connection, file, 'it is not an object')
  }
  const version = (document as Record<string, unknown>).openapi
  if (typeof version !== 'string' || !VERSION.test(version)) {
    throw specVersion(connection, file, version)
  }
  const context: RefContext = { connection, root, load }
  return {
    connection,
    file,
    document: document as Readonly<Record<string, unknown>>,
    whole: (value) => inlined(context, value, { file: path, trail: [] }),
  }
}
