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
