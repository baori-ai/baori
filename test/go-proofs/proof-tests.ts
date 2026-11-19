import { goProof } from './runner.js'

/** Each criterion id and the Go test, or Go tests, that prove it, each as package/TestName. */
export type ProofRows = Readonly<Record<string, string | readonly string[]>>

/**
 * Gives, for a criterion id of the rows, a test body that passes only when each of its Go tests ran and passed. The
 * test title stays a literal at its own test call; the rows hold only the Go test names, which join the file's one
 * batched go test run, as goProof does.
 */
export function goProofsBy(rows: ProofRows): (id: string) => () => Promise<void> {
  return (id) => {
    const proving = rows[id]
    if (proving === undefined) throw new Error(`no Go proof is named for ${id}`)
    return goProof(...(typeof proving === 'string' ? [proving] : proving))
  }
}
