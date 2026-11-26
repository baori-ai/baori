/**
 * The safe YAML reader of case files. A case file is one plain document: no anchors, aliases or tags (an alias is a
 * way to build a very large value from a small file, a tag is a way to ask the parser for a type), no second
 * document, only text keys and finite numbers. It reads with the yaml package's parser but never through yamlOf.
 */
import { isScalar, parseAllDocuments, visit, type Document } from 'yaml'

import type { BuildError } from '../errors/BuildError.js'
import { caseYamlUnsafe } from '../seams/errors.js'

/** The most a case file may hold: 256 KiB of UTF-8, far above a real case and far below a memory problem. */
const maxCaseBytes: number = 256 * 1024

const refuse = (reason: string): BuildError => caseYamlUnsafe(reason)

/** The documents of a text; a parser stop on nesting deeper than a case could need is a refusal, not a crash. */
function parsed(text: string): Document.Parsed[] {
  try {
    return parseAllDocuments(text, { logLevel: 'error' }) as Document.Parsed[]
  } catch (error) {
    const [at] = (error as { linePos?: { line: number; col: number }[] }).linePos ?? []
    const place = at === undefined ? '' : ` at line ${String(at.line)} column ${String(at.col)}`
    throw refuse(`does not parse as YAML${place}`)
  }
}

/** Why one node may not stand in a case file (an anchor or any tag, even a core one such as !!str or !!binary). */
function nodeProblem(node: { anchor?: string; tag?: string }): string | undefined {
  if (node.anchor !== undefined) return 'holds an anchor'
  if (node.tag !== undefined) return 'holds a tag'
  return undefined
}

/** A %YAML or %TAG directive: a case file is plain YAML and asks the parser for nothing. */
function directiveProblem(document: Document): string | undefined {
  const tags = Object.keys(document.directives?.tags ?? {}).filter((handle) => handle !== '!!')
  if (tags.length > 0) return 'holds a %TAG directive'
  if (document.directives?.yaml.explicit === true) return 'holds a %YAML directive'
  return undefined
}

/**
 * The first thing in a parsed document that a case file may not hold, as a phrase, or nothing. Every node is
 * visited: maps, lists, scalars and the scalars used as keys, each through its own visitor (the yaml package's
 * Node visitor is only a fallback, so a check there would skip scalars).
 */
function unsafePart(document: Document): string | undefined {
  const directive = directiveProblem(document)
  if (directive !== undefined) return directive
  let found: string | undefined
  const stop = (problem: string | undefined): symbol | undefined => {
    found = problem
    return problem === undefined ? undefined : visit.BREAK
  }
  visit(document, {
    Alias: () => stop('holds an alias'),
    Map: (_key, map) => stop(nodeProblem(map)),
    Seq: (_key, seq) => stop(nodeProblem(seq)),
    Pair: (_key, pair) =>
      stop(
        isScalar(pair.key) && typeof pair.key.value === 'string'
          ? undefined
          : 'holds a key that is not text',
      ),
    Scalar: (_key, scalar) =>
      stop(
        nodeProblem(scalar) ??
          (typeof scalar.value === 'number' && !Number.isFinite(scalar.value)
            ? 'holds .inf or .nan'
            : undefined),
      ),
  })
  return found
}

/**
 * Reads the text of a case file into plain data. Refuses, with case-yaml-unsafe, text that is too large, empty, not
 * YAML, has more than one document, or holds a directive, anchor, alias, tag (on any node, keys included),
 * non-text key, .inf or .nan.
 */
export function safeCaseYaml(text: string): unknown {
  if (Buffer.byteLength(text, 'utf8') > maxCaseBytes)
    throw refuse('is larger than 256 KiB, which is far more than a case needs')
  const documents = parsed(text)
  if (documents.length > 1) throw refuse('holds a second YAML document')
  const [document] = documents
  if (document === undefined) throw refuse('is empty')
  if (document.errors.length > 0) throw refuse('does not parse as YAML')
  if (document.warnings.length > 0) throw refuse('holds a tag')
  const unsafe = unsafePart(document)
  if (unsafe !== undefined) throw refuse(unsafe)
  return document.toJS()
}
