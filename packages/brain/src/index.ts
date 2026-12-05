import { createHash } from 'node:crypto'

import { brainTools as declare, offeredTo, type BrainTool } from './tools.ts'

export { brainSchedules, scheduleBrain, type Verbs } from './schedule.ts'
export { offeredTo, type BrainTool }

/** The module name baori.config.ts lists in modules to load the Brain's agents read only. */
export const moduleName = '@baori/brain'

const digest = (parts: readonly string[]): string =>
  `sha256:${createHash('sha256')
    .update(parts.map((part) => `${part}\0`).join(''))
    .digest('hex')}`

/** The tools of the built-in baori connection the Brain's agents are granted, as the build's tools table holds them. */
export const brainTools = (): Readonly<Record<string, BrainTool>> => declare(digest)
