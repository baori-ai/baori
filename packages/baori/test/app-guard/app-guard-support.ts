import { appGuard, type GuardSettings } from '../../src/cli/hook/guard/app-guard-hook.js'
import type { Repo } from '../create/repo-kinds.js'

/** The id of the saved case the tests use, made up. */
export const savedCase = 'C-01M89HTRXP29V1Q0SWGP814FR5'

/** Saves a made-up case in the app of a repository, as baori case:add leaves it. */
export const withCase = (repo: Repo): string => {
  const way = repo.app.slice(repo.top.length + 1)
  return repo.write(`${way}/.baori/cases/${savedCase}.yaml`, 'summary: needle\n')
}

/** Why the guard refuses a call, or undefined when it lets it pass. */
export function refusalOf(stdin: string, settings: GuardSettings): string | undefined {
  const { stdout } = appGuard(stdin, settings)
  if (stdout === '') return undefined
  const said = JSON.parse(stdout) as {
    hookSpecificOutput: Record<string, string>
  }
  const { hookEventName, permissionDecision, permissionDecisionReason } = said.hookSpecificOutput
  if (hookEventName !== 'PreToolUse' || permissionDecision !== 'deny') throw new Error(stdout)
  return permissionDecisionReason
}

/** One call of a tool in a session opened in a folder, as Claude Code sends it, in the folder the session is in now. */
export function called(
  tool: string,
  input: Record<string, unknown>,
  at: { readonly opened: string; readonly cwd?: string },
): string | undefined {
  const cwd = at.cwd ?? at.opened
  const call = {
    session_id: 's-1',
    cwd,
    hook_event_name: 'PreToolUse',
    tool_name: tool,
    tool_input: input,
  }
  return refusalOf(JSON.stringify(call), { cwd, projectDir: at.opened })
}

/** One shell command in a session opened in a folder. */
export const ran = (command: string, opened: string): string | undefined =>
  called('Bash', { command }, { opened })
