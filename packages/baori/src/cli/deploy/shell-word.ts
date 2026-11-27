/**
 * One value as a single shell word, so a printed command pastes as one command: the rule of quoted() in
 * packages/mcp/src/handover.ts.
 */

/** A shell word that is safe as it stands: letters, digits and a few signs that mean nothing to a shell. */
const plain = /^[A-Za-z0-9_./:=@%+-]+$/u

/** Left as it is when plain, else in single quotes with each quote escaped. */
export function shellWord(value: string): string {
  return plain.test(value) ? value : `'${value.replaceAll("'", `'\\''`)}'`
}
