import { fileURLToPath } from 'node:url'

import { runTool, type ToolResult } from '../build/image/run-tool.js'

/** How the Go deploy command (runtime/cmd/deploy) is run: its arguments, giving its output. */
export type RunDeploy = (args: readonly string[]) => Promise<ToolResult>

const runtimeFolder = fileURLToPath(new URL('../../../../../runtime', import.meta.url))

/**
 * The CLI's runner: go run ./cmd/deploy in Baori's runtime folder of this repository. Only baori deploy and baori
 * rollback inject it; the baori/deploy library never imports it, so a caller outside this repository brings its own.
 */
export const goDeploy: RunDeploy = (args) =>
  runTool('go', { args: ['run', './cmd/deploy', ...args], cwd: runtimeFolder })
