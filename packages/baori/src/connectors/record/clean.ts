import type { McpResult } from '../mcp/guard-mcp.js'

interface Block {
  readonly type?: unknown
  readonly text?: unknown
}

/** The text blocks of an answer's content, joined. It is the server's own text and untrusted. */
export function textOf(result: McpResult): string {
  const blocks = Array.isArray(result.content) ? (result.content as Block[]) : []
  return blocks
    .filter((block) => block.type === 'text' && typeof block.text === 'string')
    .map((block) => String(block.text))
    .join('\n')
}

/** What a call answered: the structured content when the server gave it, or its text under text. */
export function answerOf(result: McpResult): unknown {
  return result.structuredContent ?? { text: textOf(result) }
}

/** An answer with the key values taken out, and the names of the keys that were in it. */
export interface Cleaned {
  readonly answer: unknown
  readonly removed: readonly string[]
}

/**
 * Takes the value of every env key a connection reads out of an answer, wherever it sits, and
 * leaves the name of the key in its place. The names of the keys found come back, never a value.
 */
export function withoutKeys(answer: unknown, keys: Readonly<Record<string, string>>): Cleaned {
  let text = JSON.stringify(answer)
  const removed: string[] = []
  for (const [key, value] of Object.entries(keys)) {
    const written = JSON.stringify(value).slice(1, -1)
    if (written === '' || !text.includes(written)) continue
    text = text.split(written).join(`[${key} removed]`)
    removed.push(key)
  }
  return { answer: JSON.parse(text) as unknown, removed }
}
