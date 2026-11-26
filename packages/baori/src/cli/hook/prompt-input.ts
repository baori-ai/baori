/** Reads what Claude Code sends a UserPromptSubmit hook on stdin. */

/** The parts of the hook input the scrub needs. */
export interface PromptInput {
  readonly prompt: string
  readonly sessionId: string
}

/** The prompt and session of the hook JSON, or nothing when the input is not that JSON. */
export function readPromptInput(stdin: string): PromptInput | undefined {
  let parsed: unknown
  try {
    parsed = JSON.parse(stdin)
  } catch {
    return undefined
  }
  if (typeof parsed !== 'object' || parsed === null) return undefined
  const { prompt, session_id: sessionId } = parsed as Record<string, unknown>
  if (typeof prompt !== 'string') return undefined
  return { prompt, sessionId: typeof sessionId === 'string' ? sessionId : '' }
}
