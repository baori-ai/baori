/** The tool names; run_log was added as a new name, never by renaming one (HT-9). */
export const TOOL_NAMES = [
  'status',
  'release',
  'rollback',
  'fix_it',
  'fix_it_tries',
  'run_log',
] as const

/** The MCP protocol version the server speaks. */
export const PROTOCOL_VERSION = '2025-06-18'
