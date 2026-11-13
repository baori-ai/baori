interface Skip {
  readonly name: string
  readonly reason: string
}

interface Money {
  readonly amount: number
  readonly currency: string
}

/** A sync report as the guard gives it: document names and counts, never a passage text or a personal value. */
export interface SyncReport {
  readonly set: string
  readonly new: readonly string[] | null
  readonly changed: readonly string[] | null
  readonly deleted: readonly string[] | null
  readonly waiting: readonly string[] | null
  readonly unchanged: number
  readonly unstructured: readonly string[] | null
  readonly personal:
    readonly { readonly document: string; readonly kinds: readonly string[] | null }[] | null
  readonly notRead: readonly Skip[] | null
  readonly refused: readonly Skip[] | null
  readonly failed: readonly Skip[] | null
  readonly embedding?: string
  readonly toEmbed: number
  readonly cost?: { readonly money?: Money; readonly tokensIn?: number }
  readonly personalOverride?: boolean
}

const listOf = <T>(items: readonly T[] | null | undefined): readonly T[] => items ?? []

const named = (label: string, names: readonly string[]): string[] =>
  names.length === 0 ? [] : [`${label}: ${names.join(', ')}`]

const moneyOf = (money: Money | undefined): string =>
  money === undefined ? 'at no stated price' : `${money.amount.toFixed(6)} ${money.currency}`

/** The report's lines, in the order 6.6 and 6.10 give: what changes, what has no structure, possible personal data, then the cost. */
export function reportLines(report: SyncReport): string[] {
  const lines = [
    `Knowledge set ${report.set}: ${String(listOf(report.new).length)} new, ${String(listOf(report.changed).length)} changed, ` +
      `${String(listOf(report.deleted).length)} deleted, ${String(report.unchanged)} unchanged.`,
    ...named('New', listOf(report.new)),
    ...named('Changed', listOf(report.changed)),
    ...named('Deleted at the source', listOf(report.deleted)),
    ...named('Waiting for their embeddings', listOf(report.waiting)),
    ...named('Documents without structure', listOf(report.unstructured)),
    ...listOf(report.personal).map(
      (flag) => `Possible personal data in ${flag.document}: ${listOf(flag.kinds).join(', ')}`,
    ),
    ...listOf(report.notRead).map((skip) => `Not read: ${skip.name} (${skip.reason})`),
    ...listOf(report.refused).map((skip) => `Refused: ${skip.name} (${skip.reason})`),
    ...listOf(report.failed).map((skip) => `Failed: ${skip.name} (${skip.reason})`),
  ]
  if (report.embedding === undefined || report.toEmbed === 0) {
    lines.push('No embeddings to make: this sync spends nothing.')
    return lines
  }
  if (report.personalOverride === true) {
    lines.push('This set is marked personal and embeds through its audited override.')
  }
  lines.push(
    `Embeddings: ${String(report.toEmbed)} passages with ${report.embedding}, ` +
      `about ${String(report.cost?.tokensIn ?? 0)} tokens, ${moneyOf(report.cost?.money)}.`,
  )
  return lines
}
