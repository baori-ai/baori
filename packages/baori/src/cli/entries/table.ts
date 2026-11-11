import type { Entries, Route } from '@baori/contract'

const header = ['kind', 'address', 'agent', 'module', 'auth', 'rate limit'] as const

function authWords({ auth, public: open }: Route): string {
  if (auth.kind === 'signature') return `signed by ${auth.connection ?? ''}`
  if (open) return 'none, this machine only'
  return auth.scope === undefined ? 'api-key' : `api-key ${auth.scope}:*`
}

function limitWords({ rateLimit }: Route): string {
  if (rateLimit === undefined) return '-'
  const limit = `${String(rateLimit.count)}/${rateLimit.per}`
  return rateLimit.burst === undefined ? limit : `${limit} burst ${String(rateLimit.burst)}`
}

const cellsOf = (route: Route): string[] => [
  route.kind,
  route.address,
  route.agent,
  route.module ?? '-',
  authWords(route),
  limitWords(route),
]

/** Every way in as a table, one line each, the columns padded to line up. */
export function waysTable(entries: Entries): string[] {
  const rows = [[...header], ...entries.routes.map(cellsOf)]
  const widths = header.map((_, column) => Math.max(...rows.map((row) => row[column]?.length ?? 0)))
  return rows.map((row) =>
    row
      .map((cell, column) => cell.padEnd(widths[column] ?? 0))
      .join('  ')
      .trimEnd(),
  )
}
