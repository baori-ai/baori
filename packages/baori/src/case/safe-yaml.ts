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

/** The first thing in a parsed document that a case file may not hold, as a phrase, or nothing. */
function unsafePart(document: Document): string | undefined {
  let found: string | undefined
  visit(document, {
    Alias() {
      found = 'holds an alias'
      return visit.BREAK
    },
    Node(_key, node) {
      if (node.anchor !== undefined) found = 'holds an anchor'
      else if (node.tag !== undefined) found = 'holds a custom tag'
      return found === undefined ? undefined : visit.BREAK
    },
    Pair(_key, pair) {
      if (!isScalar(pair.key) || typeof pair.key.value !== 'string')
        found = 'holds a key that is not text'
      return found === undefined ? undefined : visit.BREAK
    },
    Scalar(_key, scalar) {
      if (typeof scalar.value === 'number' && !Number.isFinite(scalar.value))
        found = 'holds .inf or .nan'
      return found === undefined ? undefined : visit.BREAK
    },
  })
  return found
}

/**
 * Reads the text of a case file into plain data. Refuses, with case-yaml-unsafe, text that is too large, empty, not
 * YAML, has more than one document, or holds an anchor, alias, tag, non-text key, .inf or .nan.
 */
export function safeCaseYaml(text: string): unknown {
  if (Buffer.byteLength(text, 'utf8') > maxCaseBytes)
    throw refuse('is larger than 256 KiB, which is far more than a case needs')
  const documents = parsed(text)
  if (documents.length > 1) throw refuse('holds a second YAML document')
  const [document] = documents
  if (document === undefined) throw refuse('is empty')
  if (document.errors.length > 0) throw refuse('does not parse as YAML')
  const unsafe = unsafePart(document)
  if (unsafe !== undefined) throw refuse(unsafe)
  return document.toJS()
}
