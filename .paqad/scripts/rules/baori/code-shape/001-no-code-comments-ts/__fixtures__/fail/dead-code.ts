import { join } from 'node:path'
// import { readFileSync } from 'node:fs'

/** Where the config lives. */
export const configPath = (dir: string): string => join(dir, 'agent.yaml')

// export const legacyPath = join('a', 'b');
