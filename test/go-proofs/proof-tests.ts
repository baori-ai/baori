import { test } from 'node:test'

import { goProof } from './runner.js'

/** A test title and the Go test, or Go tests, that prove it, each as package/TestName. */
export type ProofRows = Readonly<Record<string, string | readonly string[]>>

/**
 * Registers one test per row, in the order written, that passes only when each of its Go tests
 * ran and passed. The rows join the file's one batched go test run, as goProof does.
 */
export function goProofTests(rows: ProofRows): void {
  for (const [title, proving] of Object.entries(rows)) {
    void test(title, goProof(...(typeof proving === 'string' ? [proving] : proving)))
  }
}
