import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

export const DEBT_DIR = join(import.meta.dirname, '..', '..', 'docs', 'instructions', 'tech-debt')

export const FEATURE_PREFIXES = [
  'TD-01M6TWBPZV',
  'TD-01M77BT3214',
  'TD-01M75WAAN0',
  'TD-01M77BT3GQ',
  'TD-01M75WA7RB',
  'TD-01M7ASCM0G',
  'TD-01M7ASCN1F',
]

export interface Debt {
  readonly id: string
  readonly file: string
  readonly title: string
  readonly kind: string
  readonly severity: string
  readonly status: string
  readonly createdAt: string
  readonly closedReason: string
  readonly feature: boolean
}

export const KINDS = ['bug', 'debt', 'gap', 'follow-up']
export const STATUSES = ['open', 'promoted', 'closed']

const field = (text: string, name: string): string => {
  const found = new RegExp(`^${name}: (["']?)(.*)\\1$`, 'm').exec(text)
  return found?.[2] ?? ''
}

export function debts(): Debt[] {
  return readdirSync(DEBT_DIR)
    .filter((file) => /^TD-[0-9A-Z]+\.md$/.test(file))
    .map((file) => {
      const text = readFileSync(join(DEBT_DIR, file), 'utf8')
      return {
        id: file.slice(0, -3),
        file,
        title: field(text, 'title'),
        kind: field(text, 'kind'),
        severity: field(text, 'severity'),
        status: field(text, 'status'),
        createdAt: field(text, 'created_at'),
        closedReason: field(text, 'closed_reason'),
        feature: text.includes('\n## Rating\n\nRe-rated as follow-up (feature)'),
      }
    })
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id.localeCompare(a.id))
}

const SEVERITIES = ['high', 'medium', 'low']

/** A table laid out as Prettier lays it out: each column as wide as its widest cell, the rule as dashes. */
function table(head: readonly [string, string], rows: readonly [string, string][]): string[] {
  const widths = [0, 1].map((at) => Math.max(...[head, ...rows].map((row) => row[at]?.length ?? 0)))
  const row = (cells: readonly string[]): string =>
    `| ${cells.map((cell, at) => cell.padEnd(widths[at] ?? 0)).join(' | ')} |`
  return [row(head), row(widths.map((width) => '-'.repeat(width))), ...rows.map(row)]
}

export function overviewOf(all: readonly Debt[]): string {
  const open = all.filter((debt) => debt.status === 'open')
  const line = (debt: Debt): string =>
    `- [${debt.id}](${debt.file}) (${debt.kind}, ${debt.severity}): ${debt.title}`
  const counts = SEVERITIES.map((severity): [string, string] => [
    severity,
    String(open.filter((debt) => debt.severity === severity).length),
  ])
  return [
    '<!-- paqad:tech-debt:start -->',
    ...open.map(line),
    '<!-- paqad:tech-debt:end -->',
    '',
    '## Counts',
    '',
    `Re-triaged from the TD files by hardening sweep 2 on 14 November 2026: ${String(open.length)} open, ${String(all.length - open.length)} closed. Closed entries leave the list above.`,
    '',
    ...table(['Severity', 'Open'], counts),
    '',
    '## Re-rated as features',
    '',
    'These stay open as follow-up (feature): each is a feature still to build, not hardening debt, and keeps its severity.',
    '',
    ...open
      .filter((debt) => debt.feature)
      .map(
        (debt) =>
          `- [${debt.id}](${debt.file}) follow-up (feature), ${debt.severity}: ${debt.title}`,
      ),
    '',
  ].join('\n')
}
