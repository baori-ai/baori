/**
 * The case fingerprint line, committed in the test files: `case-fingerprint: <case id> <fingerprint>`. It names the
 * case and says nothing of its content.
 */
import { caseFingerprint } from '../seams/case.js'

const linePattern =
  /^[ \t]*(?:#[ \t]*)?case-fingerprint: (C-[0-7][0-9A-HJKMNP-TV-Z]{25}) (sha256:[0-9a-f]{64})[ \t]*$/gmu

/** The fingerprint line of one case, from the exact text of its case file. */
export function fingerprintLine(id: string, caseText: string): string {
  return `case-fingerprint: ${id} ${caseFingerprint(caseText)}`
}

/** Every fingerprint line in a test file, as the case id and the fingerprint it names. */
export function fingerprintLinesIn(text: string): { id: string; fingerprint: string }[] {
  return [...text.matchAll(linePattern)].map((found) => ({
    id: String(found[1]),
    fingerprint: String(found[2]),
  }))
}
