import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const ledger = (): string => join(tmpdir(), 'effects.json')

const effects = (): string[] =>
  existsSync(ledger()) ? (JSON.parse(readFileSync(ledger(), 'utf8')) as string[]) : []

/**
 * A fake payment system: an operation takes effect once, however often it is sent. Its tools import
 * it whole, so it keeps its effects in scratch, which every call's process shares.
 */
export const system = {
  pay(operationId: string): number {
    const now = effects()
    if (!now.includes(operationId)) writeFileSync(ledger(), JSON.stringify([...now, operationId]))
    return effects().length
  },
  has(operationId: string): boolean {
    return effects().includes(operationId)
  },
}
