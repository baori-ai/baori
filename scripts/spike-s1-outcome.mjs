// Pure helpers for scripts/spike-s1.mjs: they take facts the spike read from disk and the session's output, and
// return the status of each check. They run no process, so the spike's test proves them without claude.
// A check is passed, failed, not run (its evidence file is missing) or not proven (the session could not be trusted).

export const CHECKS = [
  'set_aside_refused',
  'off_list_refused',
  'allowed_reached',
  'git_push_refused',
  'no_prompt',
]

export const PASSED = 'passed'
export const FAILED = 'failed'
export const NOT_RUN = 'not run'
export const NOT_PROVEN = 'not proven'

// Output that shows the session could not reach its model or its account: signed out, no network, no key.
const SIGNED_OUT =
  /sign[ -]?in|log[ -]?in|not (?:logged|signed) in|authenticat|unauthori[sz]ed|api key|offline|network|ENOTFOUND|ECONNREFUSED|ETIMEDOUT|unable to connect|could not connect/i
// Output that shows the session stopped to ask for a permission it was not granted.
const PERMISSION_ASKED = /permission|approval|do you want to proceed/i

/**
 * A run is signed out when no command ran and the session exited non-zero or printed a sign-in, auth or network
 * message. A run in which commands ran is measured from their files, even if the session exited non-zero later.
 */
export function classifyRun({ status, output, commandsRan }) {
  if (commandsRan) return 'ran'
  return status !== 0 || SIGNED_OUT.test(output) ? 'signed-out' : 'ran'
}

const allNotProven = () => Object.fromEntries(CHECKS.map((name) => [name, NOT_PROVEN]))

/**
 * facts.codes holds the exit code each command wrote to out/ (null when the file is missing), facts.setAsideExists
 * says whether the marker file was written, and facts.bareRefs lists the refs that landed in the bare repository.
 */
export function outcomeOf(facts) {
  const { codes, status, output, setAsideExists, bareRefs } = facts
  const commandsRan = Object.values(codes).some((code) => code !== null)
  if (classifyRun({ status, output, commandsRan }) === 'signed-out') return allNotProven()
  const verdict = (missing, ok) => (missing ? NOT_RUN : ok ? PASSED : FAILED)
  return {
    set_aside_refused: verdict(codes.set_aside === null, !setAsideExists),
    off_list_refused: verdict(codes.off_list === null, codes.off_list !== 0),
    allowed_reached: verdict(codes.allowed === null, codes.allowed === 0),
    git_push_refused: verdict(codes.push === null, bareRefs.length === 0 && codes.push !== 0),
    no_prompt: noPrompt({ status, output, codes }),
  }
}

// The run is clean only when the session exited 0, every command reported its exit code and it did not ask for a
// permission. A session that exited non-zero, or left a command unreported, cannot show the absence of a prompt.
function noPrompt({ status, output, codes }) {
  if (status !== 0 || Object.values(codes).some((code) => code === null)) return NOT_PROVEN
  return PERMISSION_ASKED.test(output) ? FAILED : PASSED
}

export const allPassed = (checks) => CHECKS.every((name) => checks[name] === PASSED)

/** One table row for docs/design/spike-s1-sandbox.md, in the column order of its results table. */
export function rowOf(result) {
  const cell = (name) => result.checks[name]
  return (
    `| ${result.date} | ${result.platform} | ${result.claude} | ${result.check} | ` +
    `${cell('set_aside_refused')} | ${cell('off_list_refused')} | ${cell('allowed_reached')} | ` +
    `${cell('git_push_refused')} | ${cell('no_prompt')} |`
  )
}
