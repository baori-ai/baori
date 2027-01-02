/** What the app guard says when it refuses a call. */
import type { HookOutcome } from '../scrub-hook.js'
import type { Reached } from './reach.js'

/** An explicit refusal, in the form Claude Code and Codex read before a tool runs. */
export const refuse = (why: string): HookOutcome => ({
  stdout: `${JSON.stringify({
    hookSpecificOutput: {
      hookEventName: 'PreToolUse',
      permissionDecision: 'deny',
      permissionDecisionReason: why,
    },
  })}\n`,
  code: 0,
})

/** For a call that cannot be read, or a fault inside the guard. */
export const unread =
  'Baori could not check this tool call, so it was stopped to be safe. Nothing was read or changed. Try again, and if it keeps happening check that the Baori plugin is up to date.'

const stays = ' Saved cases stay closed to the AI there too; only the case tools of Baori use them.'

/** For a call that names the app folder or a saved case. */
export const closed = ({ app, savedCase }: Reached): string =>
  `Nothing was read or changed. Open ${app} in your AI tool to work on the agent.${savedCase ? stays : ''}`

/** For a search that also reads ignored files while a saved case exists, with the search to run in its place. */
export const readsCases = (app: string, safe: string): string =>
  `Nothing was read or changed. This search also reads files that git ignores, and ${app} holds saved cases. Search in this form, which skips them: ${safe}`

/** Words as they are typed in a shell. */
export const typed = (words: readonly string[]): string =>
  words
    .map((word) => (/^[\w@%+=:,./-]+$/u.test(word) ? word : `'${word.replaceAll("'", `'\\''`)}'`))
    .join(' ')
