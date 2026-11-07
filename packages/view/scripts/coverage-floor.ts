import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'

import ts from 'typescript'

const FLOOR = 95
const GATED = ['src/state', 'src/diagram', 'src/data']

export interface FileCover {
  readonly file: string
  readonly lines: ReadonlyMap<number, number>
  readonly branches: readonly number[]
  readonly functions: readonly number[]
  readonly calls: ReadonlyMap<number, number>
}

interface Building {
  file: string
  lines: Map<number, number>
  branches: number[]
  functions: number[]
  named: Map<string, number>
  calls: Map<number, number>
}

const started = (file: string): Building => ({
  file,
  lines: new Map(),
  branches: [],
  functions: [],
  named: new Map(),
  calls: new Map(),
})

const take = (record: Building, line: string): void => {
  const [kind, rest = ''] = line.split(':')
  const parts = rest.split(',')
  if (kind === 'DA') record.lines.set(Number(parts[0]), Number(parts[1]))
  if (kind === 'BRDA') record.branches.push(parts[3] === '-' ? 0 : Number(parts[3]))
  if (kind === 'FN') record.named.set(parts.slice(1).join(','), Number(parts[0]))
  if (kind === 'FNDA') {
    record.functions.push(Number(parts[0]))
    const at = record.named.get(parts.slice(1).join(','))
    if (at !== undefined) record.calls.set(at, Number(parts[0]))
  }
}

/** Reads the lcov Node writes into one record per source file. */
export function parseLcov(text: string): readonly FileCover[] {
  const records: Building[] = []
  for (const line of text.split('\n')) {
    if (line.startsWith('SF:')) records.push(started(line.slice(3)))
    else {
      const record = records.at(-1)
      if (record !== undefined) take(record, line)
    }
  }
  return records
}

const isErased = (node: ts.Node): boolean =>
  ts.isInterfaceDeclaration(node) ||
  ts.isTypeAliasDeclaration(node) ||
  (ts.isImportDeclaration(node) &&
    node.importClause?.phaseModifier === ts.SyntaxKind.TypeKeyword) ||
  (ts.isExportDeclaration(node) && node.isTypeOnly)

const arrowOf = (node: ts.Statement): ts.ArrowFunction | undefined => {
  if (!ts.isVariableStatement(node)) return undefined
  const value = node.declarationList.declarations[0]?.initializer
  return value !== undefined && ts.isArrowFunction(value) ? value : undefined
}

/** The lcov's first function inside these lines is the arrow itself, and it ran if it was called. */
const ranWithin = (calls: ReadonlyMap<number, number>, from: number, to: number): boolean => {
  const first = [...calls.keys()]
    .filter((line) => line >= from && line <= to)
    .sort((a, b) => a - b)[0]
  return first !== undefined && (calls.get(first) ?? 0) > 0
}

/**
 * The lines Node reports as uncovered that hold no code a run could reach: types, comments, blanks,
 * and the lines tsx's source map loses from an arrow that spans lines: up to its block, or all of an
 * expression, but those only once the lcov says that arrow ran, as an uncalled one is untested code.
 */
export function erasedLines(
  source: string,
  calls: ReadonlyMap<number, number> = new Map(),
): ReadonlySet<number> {
  const file = ts.createSourceFile('file.ts', source, ts.ScriptTarget.ESNext, true)
  const erased = new Set<number>()
  const lineOf = (at: number): number => file.getLineAndCharacterOfPosition(at).line + 1
  const mark = (from: number, to: number): void => {
    for (let line = from; line <= to; line += 1) erased.add(line)
  }
  for (const node of file.statements) {
    const start = lineOf(node.getStart())
    const before = node.getFullStart()
    mark(before === 0 ? 1 : lineOf(before) + 1, start - 1)
    if (isErased(node)) mark(start, lineOf(node.getEnd()))
    const arrow = arrowOf(node)
    if (arrow !== undefined && lineOf(arrow.getEnd()) > start) {
      const end = lineOf(arrow.getEnd())
      if (ts.isBlock(arrow.body)) mark(start, lineOf(arrow.body.getStart()))
      else if (ranWithin(calls, start, end)) mark(start, end)
    }
  }
  source.split('\n').forEach((text, at) => {
    if (text.trim() === '') erased.add(at + 1)
  })
  return erased
}

const percent = (covered: number, total: number): number =>
  total === 0 ? 100 : (covered / total) * 100

const hit = (counts: readonly number[]): number => counts.filter((count) => count > 0).length

const lineCounts = (cover: FileCover, erased: ReadonlySet<number>): readonly number[] =>
  [...cover.lines].filter(([line]) => !erased.has(line)).map(([, count]) => count)

const shortfalls = (cover: FileCover, erased: ReadonlySet<number>): readonly string[] => {
  const counted = lineCounts(cover, erased)
  const figures = [
    ['lines', percent(hit(counted), counted.length)],
    ['branches', percent(hit(cover.branches), cover.branches.length)],
    ['functions', percent(hit(cover.functions), cover.functions.length)],
  ] as const
  return figures
    .filter(([, figure]) => figure < FLOOR)
    .map(
      ([name, figure]) =>
        `${cover.file} has ${name} at ${figure.toFixed(2)}, under ${String(FLOOR)}`,
    )
}

/** Every sentence owed: a gated file under the floor on any figure, or one no test loaded. */
export function judge(
  covers: readonly FileCover[],
  gated: readonly string[],
  readSource: (file: string) => string,
): readonly string[] {
  const byFile = new Map(covers.map((cover) => [cover.file, cover]))
  return gated.flatMap((file) => {
    const cover = byFile.get(file)
    if (cover === undefined) return [`${file} is left untested: no test loaded it`]
    return shortfalls(cover, erasedLines(readSource(file), cover.calls))
  })
}

const gatedFiles = (root: string): readonly string[] =>
  GATED.map((folder) => join(root, folder))
    .filter((folder) => existsSync(folder))
    .flatMap((folder) =>
      readdirSync(folder, { withFileTypes: true, recursive: true })
        .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
        .map((entry) => relative(root, join(entry.parentPath, entry.name))),
    )

const main = (report: string): number => {
  const root = process.cwd()
  if (!existsSync(report)) {
    process.stderr.write(`There is no coverage report at ${report}: run the tests first.\n`)
    return 1
  }
  const said = judge(parseLcov(readFileSync(report, 'utf8')), gatedFiles(root), (file) =>
    readFileSync(join(root, file), 'utf8'),
  )
  for (const sentence of said) process.stderr.write(`${sentence}\n`)
  return said.length === 0 ? 0 : 1
}

if (process.argv[1]?.endsWith('coverage-floor.ts') === true) {
  process.exitCode = main(process.argv[2] ?? 'coverage/lcov.info')
}
