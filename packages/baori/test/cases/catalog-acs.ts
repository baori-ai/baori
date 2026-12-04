import type { CatalogCode } from '../../src/index.js'

/** The criterion each catalog case of the errors test proves, said after its title. */
export const acs: Partial<Record<CatalogCode, string>> = {
  'type-mismatch': ' (AC-6)',
  'later-key': ' (AC-6)',
  'duplicate-key': ' (AC-6)',
  'approval-without-write': ' (AC-6)',
  'invalid-plan': ' (AC-9)',
  'connection-unknown-driver': ' (AC-16)',
  'missing-property': ' (AC-7)',
  'unknown-key': ' (AC-7)',
  'duplicate-id': ' (AC-7)',
  'invalid-schema': ' (AC-7)',
  undeclared: ' (AC-7)',
  'write-without-access': ' (AC-7)',
  'connector-grant-source-only': ' (AC-1005)',
}
