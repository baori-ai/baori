import type { Entries, Route } from '@baori/contract'

const header = ['kind', 'address', 'agent', 'module', 'auth', 'rate limit'] as const

function authWords({ auth, public: open }: Route): string {
  if (open) return 'none, this machine only'
  return auth.scope === undefined ? 'api-key' : `api-key ${auth.scope}:*`
}

const cellsOf = (route: Route): string[] => [
  route.kind,
  route.address,
  route.agent,
  route.module ?? '-',
  authWords(route),
  route.rateLimit === undefined ? '-' : `${String(route.rateLimit.count)}/${route.rateLimit.per}`,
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
