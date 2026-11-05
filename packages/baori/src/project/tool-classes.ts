import { readFileSync } from 'node:fs'
import { basename, dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { kebabCase } from '../names.js'
import { readCode } from './code-text.js'

const START = String.raw`\p{ID_Start}_$`
const WORD = String.raw`\p{ID_Continue}$`
const NAME = String.raw`[${START}][${WORD}]*`
const HEAD_MOST = 2000
const UP_TO = `{0,${String(HEAD_MOST)}}`
const FRAMEWORK_ENTRY = fileURLToPath(new URL('../index', import.meta.url))

const CLASS = new RegExp(
  String.raw`(?<![.${WORD}])(?:(export) (?:default )?)?(declare )?(abstract )?class(?![${WORD}])(?= ?[${START}\\<])`,
  'gu',
)
const OWN_NAME = new RegExp(String.raw`^ ?(?!extends\b|implements\b)(${NAME})`, 'u')
const BASE = new RegExp(String.raw`^ ?extends (${NAME}(?:\.${NAME})*)`, 'u')
const AFTER_BASE = /^ ?(?:\{|implements\b)/
const IMPORT = new RegExp(
  String.raw`\bimport\b ?(type )?([^'"\x60;=()]${UP_TO}?) ?from ?['"]([^'"]*)['"]`,
  'gu',
)
const NAMED = new RegExp(String.raw`\{([^}]*)\}`, 'u')
const STAR = new RegExp(String.raw`\* ?as (${NAME})`, 'u')
const EXPORT_LIST = new RegExp(String.raw`\bexport ?\{([^}]${UP_TO})\}(?! ?from\b)`, 'gu')
const EXPORT_DEFAULT = new RegExp(String.raw`\bexport default (${NAME})`, 'gu')
const MISREAD_CLASS = new RegExp(
  String.raw`(?<![.${WORD}])class(?![${WORD}])\s*(?:(?!extends\b)(${NAME}))?[^{;]${UP_TO}?\bextends\b`,
  'gu',
)
const OWNER = new RegExp(String.raw`^const\s+(${NAME})[^;]*$`, 'u')

/** The keys a tool file gives: sure ones can clash, loose ones only satisfy a connection. */
export interface ToolRead {
  readonly sure: readonly string[]
  readonly loose: readonly string[]
}

interface ClassRead {
  readonly at: number
  readonly name: string | undefined
  readonly base: string | undefined
  readonly plainBase: boolean
  readonly noBase: boolean
  readonly exported: boolean
  readonly ambient: boolean
  readonly abstract: boolean
  readonly topLevel: boolean
}

type Head = Pick<ClassRead, 'name' | 'base' | 'plainBase' | 'noBase'>
type Keyed = Pick<ClassRead, 'at' | 'name'>

function pastGenerics(text: string): string | undefined {
  const trimmed = text.trimStart()
  if (!trimmed.startsWith('<')) return text
  let depth = 0
  for (let at = 0; at < trimmed.length; at += 1) {
    const char = trimmed[at]
    if (char === '<') depth += 1
    if (char === '>' && trimmed[at - 1] !== '=') depth -= 1
    if (depth === 0) return trimmed.slice(at + 1)
  }
  return undefined
}

function headOf(rest: string): Head {
  const named = OWN_NAME.exec(rest)
  const name = named?.[1]
  const afterName = pastGenerics(rest.slice(named?.[0].length ?? 0))
  if (afterName === undefined) return { name, base: undefined, plainBase: false, noBase: false }
  const found = BASE.exec(afterName)
  const after = found === null ? undefined : pastGenerics(afterName.slice(found[0].length))
  return {
    name,
    base: found?.[1],
    plainBase: after !== undefined && AFTER_BASE.test(after),
    noBase: AFTER_BASE.test(afterName),
  }
}

function classesOf(code: string): ClassRead[] {
  let depth = 0
  let walked = 0
  return [...code.matchAll(CLASS)].map((match) => {
    for (; walked < match.index; walked += 1) {
      if (code[walked] === '{') depth += 1
      if (code[walked] === '}') depth -= 1
    }
    const end = match.index + match[0].length
    return {
      ...headOf(code.slice(end, end + HEAD_MOST)),
      at: match.index,
      exported: match[1] !== undefined,
      ambient: match[2] !== undefined,
      abstract: match[3] !== undefined,
      topLevel: depth === 0,
    }
  })
}

function isBaori(from: string, file: string): boolean {
  return (
    from === 'baori' || resolve(dirname(file), from).replace(/\.[jt]s$/, '') === FRAMEWORK_ENTRY
  )
}

function toolNamesIn(clause: string): string[] {
  const parts = (NAMED.exec(clause)?.[1] ?? '').split(',').map((part) => part.trim())
  const named = parts.flatMap((part) => {
    const [imported, local = imported] = part.split(/ as /)
    return imported === 'Tool' && local !== undefined ? [local] : []
  })
  const star = STAR.exec(clause)?.[1]
  return star === undefined ? named : [...named, `${star}.Tool`]
}

function toolBasesOf(code: string, file: string): Set<string> {
  const imports = [...code.matchAll(IMPORT)].filter(
    ([, typeOnly, , from = '']) => typeOnly === undefined && isBaori(from, file),
  )
  return new Set(imports.flatMap(([, , clause = '']) => toolNamesIn(clause)))
}

function exportedNamesOf(code: string): Set<string> {
  const listed = [...code.matchAll(EXPORT_LIST)].flatMap(([, list = '']) =>
    list.split(',').map((part) => part.trim().split(' ')[0] ?? ''),
  )
  const defaults = [...code.matchAll(EXPORT_DEFAULT)].map(([, name = '']) => name)
  return new Set([...listed, ...defaults])
}

function isSure(read: ClassRead, bases: ReadonlySet<string>, listed: ReadonlySet<string>): boolean {
  if (read.name === undefined) return false
  const namesTool = read.plainBase && read.base !== undefined && bases.has(read.base)
  const isExported = read.exported || listed.has(read.name)
  return namesTool && isExported && read.topLevel && !read.ambient
}

function keysOf(reads: readonly Keyed[], text: string, file: string): string[] {
  const keys = reads.flatMap(({ at, name }) => {
    if (name !== undefined) return [kebabCase(name)]
    const before = text.slice(Math.max(0, at - HEAD_MOST), at)
    const owner = OWNER.exec(before.slice(before.lastIndexOf('const')))?.[1]
    const own = kebabCase(basename(file, '.ts'))
    return owner === undefined ? [own] : [own, kebabCase(owner)]
  })
  return [...new Set(keys)]
}

/**
 * Reads the one tool file as text, imports nothing and opens no other file. A key is sure, and can
 * clash, only for an exported concrete top level class whose base is Tool imported from baori. Any
 * other class with a base gives a loose key, which only satisfies a connection: a class with no name
 * gives the file name and the constant that holds it.
 */
export function readToolFile(file: string): ToolRead {
  const source = readFileSync(file, 'utf8')
  const { code, certain } = readCode(source)
  if (!certain) {
    const misread = [...source.matchAll(MISREAD_CLASS)].map((m) => ({ at: m.index, name: m[1] }))
    return { sure: [], loose: keysOf(misread, source, file) }
  }
  const bases = toolBasesOf(code, file)
  const exported = exportedNamesOf(code)
  const keyed = classesOf(code).filter((read) => !read.abstract && !read.noBase)
  const judged = (sure: boolean): readonly Keyed[] =>
    keyed.filter((read) => isSure(read, bases, exported) === sure)
  return { sure: keysOf(judged(true), code, file), loose: keysOf(judged(false), code, file) }
}
