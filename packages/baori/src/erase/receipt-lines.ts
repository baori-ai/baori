/**
 * The erase receipt as a person reads it: each part with the records it erased and could not, and what still holds
 * the subject with when it goes. It names the request reference and the salted fingerprint, never the person.
 */
import type { EraseSubjectReport } from '../seams/ai-first.js'

const day = (when: string): string => when.slice(0, 10)

const count = (n: number, one: string, many: string): string =>
  `${String(n)} ${n === 1 ? one : many}`

function partLines(report: EraseSubjectReport): string[] {
  if (report.parts.length === 0) return ['No store on the server held anything about it.']
  return report.parts.map(({ part, erased, failed, next_step }) => {
    const done = `${part}: ${count(erased, 'record', 'records')} erased`
    if (failed === 0) return `${done}.`
    const left = `${done}, ${count(failed, 'record', 'records')} could not be erased.`
    return next_step === undefined ? `${left} Run baori erase again.` : `${left} ${next_step}`
  })
}

function heldLines(report: EraseSubjectReport): string[] {
  const releases = report.still_held.filter(({ where }) => where === 'signed_release')
  const backups = report.still_held.filter(({ where }) => where === 'backup')
  const last = (list: readonly { until: string }[]): string =>
    day(
      list
        .map(({ until }) => until)
        .sort()
        .at(-1) ?? '',
    )
  const lines: string[] = []
  if (releases.length > 0)
    lines.push(
      `Still inside: ${count(releases.length, 'signed release', 'signed releases')} (removed as they age out, the last by ${last(releases)}).`,
    )
  if (backups.length > 0)
    lines.push(
      `Still inside: ${count(backups.length, 'backup', 'backups')} (they expire by ${last(backups)}).`,
    )
  if (lines.length === 0) lines.push('Nothing else on the server still holds it.')
  return lines
}

/** The lines of an erase receipt, in the order a person reads them. */
export function receiptLines(report: EraseSubjectReport, again: boolean): string[] {
  return [
    `Erase receipt ${report.request_ref}, subject fingerprint ${report.subject_fingerprint}.`,
    ...(again
      ? [
          'The server had already run this request. This is the same receipt; nothing new was erased.',
        ]
      : []),
    ...partLines(report),
    ...heldLines(report),
  ]
}
